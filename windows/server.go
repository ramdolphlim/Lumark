package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host is what the platform shell (Windows window, or the dev stub) provides to the core.
type Host interface {
	PickOpen() string   // native path, "" if cancelled
	PickFolder() string // native path, "" if cancelled
	CloseWindow()
	ToggleFullScreen()
	ExitFullScreen()
	SetAppearance(mode string) // system | light | dark
	SetTitle(title string)
	SystemDark() bool
	OpenExternal(u string)
	OpenWithSystem(p string)
	Reveal(p string)
	DefaultApps() map[string]any    // md, html: is Lumark the default? mdApp, htmlApp: name of the current one
	SetDefaultApps() map[string]any // same, plus needsSettings / error
	SetAppIcon(dark bool) bool
}

// App serves the web UI and the user's files over loopback HTTP, and implements the bridge
// (POST <app>/bridge) and host→page events (Server-Sent Events at <app>/events).
//
// Two origins keep documents away from the bridge, like lumark://app vs lumark://file on macOS:
//
//	http://127.0.0.1:PORT/<appToken>/…   the app shell + bridge
//	http://localhost:PORT/<fileToken>/…  user files (HTML documents run here, in an iframe)
//
// Both tokens are random per launch, so other local programs and web pages cannot reach either.
type App struct {
	host      Host
	store     *store
	version   string
	platform  string
	web       fs.FS
	port      int
	appToken  string
	fileToken string

	mu      sync.Mutex
	allowed []string
	pending []string
	ready   bool
	// the page process died (e.g. out of memory) and was reloaded
	recovered bool
	subs      map[chan []byte]struct{}
	fw        closer
	tw        closer

	OnSmoke func(json.RawMessage)
}

var mediaExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields("png jpg jpeg gif webp svg bmp avif heic ico tif tiff mp4 mov m4v webm mp3 m4a wav ogg flac aac woff woff2 ttf otf css") {
		mediaExt[e] = true
	}
}

func randToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func NewApp(host Host, web fs.FS, version, platform string) *App {
	return &App{host: host, web: web, version: version, platform: platform, store: openStore(),
		appToken: randToken(), fileToken: randToken(), subs: map[chan []byte]struct{}{}}
}

// Start listens on a random loopback port (IPv4, plus IPv6 when available because "localhost" may resolve to ::1).
func (a *App) Start() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	a.port = ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	if ln6, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", a.port)); err == nil {
		go srv.Serve(ln6)
	}
	return nil
}

func (a *App) AppURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/%s/index.html", a.port, a.appToken)
}
func (a *App) appHost() string { return fmt.Sprintf("127.0.0.1:%d", a.port) }
func (a *App) fileOrigin() string {
	return fmt.Sprintf("http://localhost:%d/%s", a.port, a.fileToken)
}

// Open is called for a path from the command line, a drop, or a second instance.
func (a *App) Open(p string) {
	a.mu.Lock()
	ready := a.ready
	if !ready {
		a.pending = append(a.pending, p)
	}
	a.mu.Unlock()
	if ready {
		a.Push("onOpenPath", toJS(p))
	}
}

// Push calls window.Lumark[fn](...args) in the page.
func (a *App) Push(fn string, args ...any) {
	if args == nil {
		args = []any{}
	}
	b, _ := json.Marshal(map[string]any{"fn": fn, "args": args})
	a.mu.Lock()
	defer a.mu.Unlock()
	for ch := range a.subs {
		select {
		case ch <- b:
		default:
		}
	}
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	token, rest, _ := strings.Cut(p, "/")
	switch token {
	case a.appToken:
		if r.Host != a.appHost() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch rest {
		case "bridge":
			a.serveBridge(w, r)
		case "events":
			a.serveEvents(w, r)
		default:
			a.serveApp(w, r, rest)
		}
	case a.fileToken:
		if r.Host != fmt.Sprintf("localhost:%d", a.port) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		a.serveFile(w, r, rest)
	default:
		http.NotFound(w, r)
	}
}

// ---------- app shell ----------

func (a *App) serveApp(w http.ResponseWriter, r *http.Request, rest string) {
	if rest == "" {
		rest = "index.html"
	}
	name := path.Clean(rest)
	if strings.HasPrefix(name, "..") || name == "mock.js" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(a.web, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if name == "index.html" {
		hostJS := fmt.Sprintf(`<script>window.LumarkHost={bridge:"http",platform:%q,version:%q}</script>`, a.platform, a.version)
		data = bytes.Replace(data, []byte("<head>"), []byte("<head>\n"+hostJS), 1)
	}
	w.Header().Set("Content-Type", mimeType(name, data))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

// ---------- user files ----------

func (a *App) isAllowed(p string) bool {
	if mediaExt[strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".")] {
		return true
	}
	lp := normCase(p)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, d := range a.allowed {
		if strings.HasPrefix(lp, d) {
			return true
		}
	}
	return false
}

func normCase(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

func (a *App) allow(dir string, reset bool) {
	d := normCase(filepath.Clean(dir))
	if !strings.HasSuffix(d, string(filepath.Separator)) {
		d += string(filepath.Separator)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if reset {
		a.allowed = []string{d}
		return
	}
	for _, x := range a.allowed {
		if strings.HasPrefix(d, x) {
			return
		}
	}
	a.allowed = append(a.allowed, d)
}

func (a *App) serveFile(w http.ResponseWriter, r *http.Request, rest string) {
	kind, jsPath, _ := strings.Cut(rest, "/")
	var full string
	switch kind {
	case "file":
		full = fromJS("/" + jsPath)
	case "home":
		full = fromJS("~/" + jsPath)
	default:
		http.NotFound(w, r)
		return
	}
	if !a.isAllowed(full) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	fi, err := os.Stat(full)
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Access-Control-Allow-Origin", "*")
	ext := strings.ToLower(filepath.Ext(full))
	mt := mimeType(full, nil)
	textual := strings.HasPrefix(mt, "text/") || mt == "application/javascript" || mt == "image/svg+xml" || mt == "application/json" || mt == "application/xhtml+xml"
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if textual {
		// Declare UTF-8 only when it is valid UTF-8, otherwise let <meta charset> decide (GBK etc.).
		if validUTF8(f) {
			mt += "; charset=utf-8"
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
	}
	h.Set("Content-Type", mt)
	if r.URL.Query().Get("mdr") == "1" && (ext == ".html" || ext == ".htm" || ext == ".xhtml") {
		if helper, err := fs.ReadFile(a.web, "frame-helper.js"); err == nil {
			// Streamed, so size does not matter here: an HTML document may be hundreds of MB.
			tail := "\n<script>" + string(helper) + "</script>\n"
			h.Set("Content-Length", strconv.FormatInt(fi.Size()+int64(len(tail)), 10))
			if r.Method != http.MethodHead {
				_, _ = io.Copy(w, io.MultiReader(io.LimitReader(f, fi.Size()), strings.NewReader(tail)))
			}
			return
		}
	}
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

func mimeType(name string, _ []byte) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "html", "htm":
		return "text/html"
	case "xhtml":
		return "application/xhtml+xml"
	case "js", "mjs":
		return "application/javascript"
	case "css":
		return "text/css"
	case "json", "map":
		return "application/json"
	case "svg":
		return "image/svg+xml"
	case "md", "markdown", "mdown", "mkd", "mkdn", "mdx", "txt":
		return "text/plain"
	case "woff2":
		return "font/woff2"
	case "woff":
		return "font/woff"
	case "ttf":
		return "font/ttf"
	case "otf":
		return "font/otf"
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "avif":
		return "image/avif"
	case "bmp":
		return "image/bmp"
	case "ico":
		return "image/x-icon"
	case "tif", "tiff":
		return "image/tiff"
	case "mp4", "m4v":
		return "video/mp4"
	case "mov":
		return "video/quicktime"
	case "webm":
		return "video/webm"
	case "mp3":
		return "audio/mpeg"
	case "m4a", "aac":
		return "audio/mp4"
	case "wav":
		return "audio/wav"
	case "ogg":
		return "audio/ogg"
	case "flac":
		return "audio/flac"
	case "pdf":
		return "application/pdf"
	}
	return "application/octet-stream"
}

// ---------- events ----------

func (a *App) serveEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no stream", 500)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	ch := make(chan []byte, 64)
	a.mu.Lock()
	a.subs[ch] = struct{}{}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.subs, ch)
		a.mu.Unlock()
	}()
	io.WriteString(w, ": ok\n\n")
	fl.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-ping.C:
			io.WriteString(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---------- bridge ----------

func (a *App) serveBridge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+a.appHost() {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	res, err := a.call(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(res)
}

// darkIcon reports the app icon chosen in Settings (kept in the page's settings JSON).
func (a *App) darkIcon() bool {
	var s struct {
		AppIcon string `json:"appIcon"`
	}
	if p := a.store.get().Settings; p != nil {
		_ = json.Unmarshal([]byte(*p), &s)
	}
	return s.AppIcon == "dark"
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (a *App) call(body map[string]any) (any, error) {
	str := func(k string) string { s, _ := body[k].(string); return s }
	cmd := str("cmd")
	switch cmd {
	case "getState":
		st := a.store.get()
		a.mu.Lock()
		pend := make([]string, 0, len(a.pending))
		for _, p := range a.pending {
			pend = append(pend, toJS(p))
		}
		a.pending = nil
		recovered := a.recovered
		a.recovered = false
		a.mu.Unlock()
		return map[string]any{
			"recovered":  recovered,
			"settings":   st.Settings,
			"session":    st.Session,
			"pending":    pend,
			"systemDark": a.host.SystemDark(),
			"version":    a.version,
			"platform":   a.platform,
			"fileBase":   a.fileOrigin() + "/file",
			"homeBase":   a.fileOrigin() + "/home/",
		}, nil
	case "ready":
		a.mu.Lock()
		a.ready = true
		var last string
		if n := len(a.pending); n > 0 {
			last = a.pending[n-1]
			a.pending = nil
		}
		a.mu.Unlock()
		if last != "" {
			a.Push("onOpenPath", toJS(last))
		}
		return true, nil
	case "saveSettings":
		s := str("json")
		a.store.update(func(p *persisted) { p.Settings = &s })
		return true, nil
	case "saveSession":
		s := str("json")
		a.store.update(func(p *persisted) { p.Session = &s })
		return true, nil
	case "stat":
		return fsStat(fromJS(str("path"))), nil
	case "listDir":
		hidden, _ := body["showHidden"].(bool)
		return fsList(fromJS(str("path")), hidden), nil
	case "readFile":
		p := fromJS(str("path"))
		a.allow(filepath.Dir(p), false)
		return fsRead(p, str("mode")), nil
	case "findFile":
		if p := fsFind(str("name"), fromJS(str("root")), fromJS(str("near"))); p != "" {
			return toJS(p), nil
		}
		return nil, nil
	case "setRoot":
		root := fromJS(str("path"))
		a.allow(root, true)
		a.mu.Lock()
		if a.tw != nil {
			a.tw.Close()
		}
		a.tw = newTreeWatcher(root, func() { a.Push("onTreeChanged") })
		a.mu.Unlock()
		return true, nil
	case "watch":
		p := fromJS(str("path"))
		jp := toJS(p)
		a.mu.Lock()
		if a.fw != nil {
			a.fw.Close()
		}
		if fw := newFileWatcher(p, func() { a.Push("onFileChanged", jp) }); fw != nil {
			a.fw = fw
		} else {
			a.fw = nil
		}
		a.mu.Unlock()
		return true, nil
	case "unwatch":
		a.mu.Lock()
		if a.fw != nil {
			a.fw.Close()
			a.fw = nil
		}
		a.mu.Unlock()
		return true, nil
	case "pickFolder":
		return nilIfEmpty(toJS(a.host.PickFolder())), nil
	case "pickOpen":
		return nilIfEmpty(toJS(a.host.PickOpen())), nil
	case "openExternal":
		if u, err := url.Parse(str("url")); err == nil {
			switch strings.ToLower(u.Scheme) {
			case "http", "https", "mailto", "tel", "ftp":
				a.host.OpenExternal(u.String())
			}
		}
		return true, nil
	case "openWithSystem":
		a.host.OpenWithSystem(fromJS(str("path")))
		return true, nil
	case "reveal":
		a.host.Reveal(fromJS(str("path")))
		return true, nil
	case "closeWindow":
		a.host.CloseWindow()
		return true, nil
	case "toggleFullScreen":
		a.host.ToggleFullScreen()
		return true, nil
	case "exitFullScreen":
		a.host.ExitFullScreen()
		return true, nil
	case "dragWindow", "zoomWindow":
		return true, nil // Windows has a native title bar
	case "setAppearance":
		a.host.SetAppearance(str("mode"))
		return true, nil
	case "defaultApps":
		return a.host.DefaultApps(), nil
	case "setDefaultApps":
		return a.host.SetDefaultApps(), nil
	case "setAppIcon":
		return a.host.SetAppIcon(str("style") == "dark"), nil
	case "setTitle":
		t := str("title")
		if t == "" || t == "Lumark" {
			a.host.SetTitle("Lumark")
		} else {
			a.host.SetTitle(t + " - Lumark")
		}
		return true, nil
	case "smokeResult":
		if a.OnSmoke != nil {
			raw, _ := json.Marshal(body["data"])
			a.OnSmoke(raw)
		}
		return true, nil
	}
	return nil, fmt.Errorf("unknown command %s", cmd)
}
