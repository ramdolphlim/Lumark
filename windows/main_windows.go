//go:build windows

// Lumark for Windows: a Win32 window hosting a WebView2 that shows the same web UI as the macOS app.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/ncruces/zenity"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const className = "LumarkMainWindow"

type winHost struct {
	hwnd uintptr
	wv   *edge.Chromium
	app  *App

	qmu   sync.Mutex
	queue []func()

	theme      string // system | light | dark
	fullscreen bool
	savedStyle uintptr
	savedPlace windowPlacement
	elementFS  bool
	ownIcons   bool // the window icons came from SetAppIcon
}

var host = &winHost{theme: "system"}

// run executes fn on the UI thread.
func (h *winHost) run(fn func()) {
	h.qmu.Lock()
	h.queue = append(h.queue, fn)
	h.qmu.Unlock()
	pPostMessageW.Call(h.hwnd, wmRunQueue, 0, 0)
}

func (h *winHost) drain() {
	h.qmu.Lock()
	q := h.queue
	h.queue = nil
	h.qmu.Unlock()
	for _, fn := range q {
		fn()
	}
}

// ---------- Host interface ----------

var docFilter = zenity.FileFilters{
	{Name: "Markdown / HTML", Patterns: []string{"*.md", "*.markdown", "*.mdown", "*.mkd", "*.mkdn", "*.mdx", "*.txt", "*.html", "*.htm", "*.xhtml"}, CaseFold: true},
	{Name: "所有文件", Patterns: []string{"*.*"}},
}

func (h *winHost) PickOpen() string {
	p, _ := zenity.SelectFile(zenity.Title("打开文件"), docFilter, zenity.Attach(windows.HWND(h.hwnd)))
	return p
}
func (h *winHost) PickFolder() string {
	p, _ := zenity.SelectFile(zenity.Title("选择文件夹"), zenity.Directory(), zenity.Attach(windows.HWND(h.hwnd)))
	return p
}
func (h *winHost) CloseWindow()      { h.run(func() { pPostMessageW.Call(h.hwnd, wmClose, 0, 0) }) }
func (h *winHost) ToggleFullScreen() { h.run(func() { h.setFullScreen(!h.fullscreen) }) }
func (h *winHost) ExitFullScreen()   { h.run(func() { h.setFullScreen(false) }) }
func (h *winHost) SetAppearance(mode string) {
	h.run(func() { h.theme = mode; h.applyTheme() })
}
func (h *winHost) SetTitle(t string) {
	h.run(func() { pSetWindowTextW.Call(h.hwnd, uintptr(unsafe.Pointer(u16(t)))) })
}
func (h *winHost) SystemDark() bool        { return systemDark() }
func (h *winHost) OpenExternal(u string)   { shellOpen(u) }
func (h *winHost) OpenWithSystem(p string) { shellOpen(p) }
func (h *winHost) Reveal(p string)         { h.run(func() { revealInExplorer(p) }) }

func (h *winHost) isDark() bool {
	return h.theme == "dark" || (h.theme != "light" && systemDark())
}

func (h *winHost) applyTheme() {
	dark := h.isDark()
	applyTitleBar(h.hwnd, dark)
	if h.wv != nil {
		if dark {
			h.wv.SetBackgroundColour(0x26, 0x26, 0x24, 0xFF)
		} else {
			h.wv.SetBackgroundColour(0xFA, 0xF9, 0xF5, 0xFF)
		}
	}
}

// setFullScreen switches between the normal window and a borderless window covering the monitor.
func (h *winHost) setFullScreen(on bool) {
	if on == h.fullscreen {
		return
	}
	if on {
		h.savedStyle, _, _ = pGetWindowLongPtrW.Call(h.hwnd, uintptr(gwlStyleU()))
		h.savedPlace.Length = uint32(unsafe.Sizeof(h.savedPlace))
		pGetWindowPlacement.Call(h.hwnd, uintptr(unsafe.Pointer(&h.savedPlace)))
		mon, _, _ := pMonitorFromWindow.Call(h.hwnd, 2)
		mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
		pSetWindowLongPtrW.Call(h.hwnd, uintptr(gwlStyleU()), (h.savedStyle&^wsOverlappedWindow)|wsPopup|wsVisible)
		r := mi.Monitor
		pSetWindowPos.Call(h.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
	} else {
		pSetWindowLongPtrW.Call(h.hwnd, uintptr(gwlStyleU()), h.savedStyle)
		pSetWindowPlacement.Call(h.hwnd, uintptr(unsafe.Pointer(&h.savedPlace)))
		pSetWindowPos.Call(h.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
	}
	h.fullscreen = on
	if h.app != nil {
		h.app.Push("onFullScreen", on)
	}
}

func gwlStyleU() int32 { return gwlStyle }

// ---------- window placement ----------

func (h *winHost) savePlacement() {
	wp := windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{}))}
	if h.fullscreen {
		wp = h.savedPlace
	} else {
		pGetWindowPlacement.Call(h.hwnd, uintptr(unsafe.Pointer(&wp)))
	}
	r := wp.NormalRect
	h.app.store.update(func(p *persisted) {
		p.Placement = map[string]int{"l": int(r.Left), "t": int(r.Top), "r": int(r.Right), "b": int(r.Bottom), "max": boolInt(wp.ShowCmd == swShowMaximized)}
	})
}

func (h *winHost) restorePlacement() int {
	pl := h.app.store.get().Placement
	if pl == nil || pl["r"]-pl["l"] < 200 || pl["b"]-pl["t"] < 150 {
		dpi := dpiOf(h.hwnd)
		w, ht := 1180*dpi/96, 780*dpi/96
		pSetWindowPos.Call(h.hwnd, 0, 0, 0, uintptr(w), uintptr(ht), swpNoMove|swpNoZOrder)
		return swShowNormal
	}
	wp := windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{})), ShowCmd: swShowNormal,
		NormalRect: rect{int32(pl["l"]), int32(pl["t"]), int32(pl["r"]), int32(pl["b"])}}
	pSetWindowPlacement.Call(h.hwnd, uintptr(unsafe.Pointer(&wp))) // keeps the window on a visible monitor
	if pl["max"] == 1 {
		return swShowMaximized
	}
	return swShowNormal
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------- window procedure ----------

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	h := host
	switch m {
	case wmRunQueue:
		h.drain()
		return 0
	case wmSize:
		if h.wv != nil {
			h.wv.Resize()
		}
		return 0
	case wmMove:
		if h.wv != nil {
			h.wv.NotifyParentWindowPositionChanged()
		}
	case wmSetFocus:
		if h.wv != nil {
			h.wv.Focus()
		}
	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(unsafe.Pointer(lp))
		dpi := dpiOf(hwnd)
		mmi.MinTrackSize = point{int32(640 * dpi / 96), int32(420 * dpi / 96)}
		return 0
	case wmDpiChanged:
		r := (*rect)(unsafe.Pointer(lp))
		pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder)
		return 0
	case wmSettingChange:
		if lp != 0 && windows.UTF16PtrToString((*uint16)(unsafe.Pointer(lp))) == "ImmersiveColorSet" {
			h.applyTheme()
			if h.app != nil {
				h.app.Push("onAppearance", systemDark())
			}
		}
	case wmCopyData:
		cds := (*copyDataStruct)(unsafe.Pointer(lp))
		if cds.Data == copyDataOpenPath && cds.Bytes >= 2 {
			u := unsafe.Slice((*uint16)(unsafe.Pointer(cds.Ptr)), cds.Bytes/2)
			if p := strings.TrimRight(string(utf16.Decode(u)), "\x00"); p != "" && h.app != nil {
				h.app.Open(p)
			}
		}
		bringToFront(hwnd)
		return 1
	case wmClose:
		if h.app != nil {
			h.savePlacement()
		}
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

func bringToFront(hwnd uintptr) {
	if r, _, _ := pIsIconic.Call(hwnd); r != 0 {
		pShowWindow.Call(hwnd, swRestore)
	}
	pSetForegroundWindow.Call(hwnd)
}

// ---------- single instance ----------

// forwardToRunningInstance hands the path to an already running Lumark and returns true if there was one.
func forwardToRunningInstance(path string) bool {
	pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16(`Local\Lumark.SingleInstance`))))
	if windows.GetLastError() != windows.ERROR_ALREADY_EXISTS {
		return false
	}
	var other uintptr
	for i := 0; i < 20 && other == 0; i++ { // the first instance may still be starting
		other, _, _ = pFindWindowW.Call(uintptr(unsafe.Pointer(u16(className))), 0)
		if other == 0 {
			time.Sleep(150 * time.Millisecond)
		}
	}
	if other == 0 {
		return false
	}
	if path != "" {
		u := utf16.Encode([]rune(path + "\x00"))
		cds := copyDataStruct{Data: copyDataOpenPath, Bytes: uint32(len(u) * 2), Ptr: uintptr(unsafe.Pointer(&u[0]))}
		pSendMessageW.Call(other, wmCopyData, 0, uintptr(unsafe.Pointer(&cds)))
	} else {
		bringToFront(other)
	}
	return true
}

// ---------- main ----------

func argPath() string {
	for _, a := range os.Args[1:] {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if abs, err := filepath.Abs(a); err == nil {
			return abs
		}
	}
	return ""
}

const webview2URL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

func main() {
	start := argPath()
	smoke := os.Getenv("LUMARK_SMOKE")
	if smoke == "" && forwardToRunningInstance(start) {
		return
	}
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		if smoke != "" {
			_ = os.WriteFile(smoke, []byte(`{"error":"WebView2 runtime not found"}`), 0o644)
			os.Exit(2)
		}
		if messageBox(0, "Lumark 需要 Microsoft Edge WebView2 运行时（Windows 10/11 通常已自带）。\n\n是否打开微软官网下载安装？", "Lumark", mbYesNo|mbIconWarning) == idYes {
			shellOpen(webview2URL)
		}
		os.Exit(1)
	}
	pSetCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(u16("Lumark.Reader"))))

	app := NewApp(host, embeddedWeb(), version, "windows")
	host.app = app
	if start != "" {
		app.Open(start)
	}
	if err := app.Start(); err != nil {
		messageBox(0, "无法启动："+err.Error(), "Lumark", mbIconError)
		os.Exit(1)
	}

	inst, _, _ := pGetModuleHandleW.Call(0)
	dpi := dpiOf(0)
	darkIcon := app.darkIcon()
	icon, iconSm := loadAppIcon(darkIcon, 48*dpi/96), loadAppIcon(darkIcon, 16*dpi/96)
	if darkIcon {
		go updateShortcutIcons(int(iconID(true)) - 1) // an update re-creates the shortcuts with the light icon
	}
	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	dark := systemDark()
	bg := colorref(0xFA, 0xF9, 0xF5)
	if dark {
		bg = colorref(0x26, 0x26, 0x24)
	}
	brush, _, _ := pCreateSolidBrush.Call(bg)
	wc := wndClassEx{
		Size: uint32(unsafe.Sizeof(wndClassEx{})), Style: 0x0003, // CS_HREDRAW | CS_VREDRAW
		WndProc: windows.NewCallback(wndProc), Instance: inst, Icon: icon, IconSm: iconSm,
		Cursor: cursor, Background: brush, ClassName: u16(className),
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(u16(className))), uintptr(unsafe.Pointer(u16("Lumark"))),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, 1180, 780, 0, 0, inst, 0)
	if hwnd == 0 {
		messageBox(0, "无法创建窗口。", "Lumark", mbIconError)
		os.Exit(1)
	}
	host.hwnd = hwnd
	applyTitleBar(hwnd, dark)
	show := host.restorePlacement()
	pShowWindow.Call(hwnd, uintptr(show))
	pUpdateWindow.Call(hwnd)

	wv := edge.NewChromium()
	wv.DataPath = filepath.Join(os.Getenv("LOCALAPPDATA"), "Lumark", "WebView2")
	wv.SetErrorCallback(func(err error) { fmt.Fprintln(os.Stderr, "webview2:", err) })
	wv.MessageWithAdditionalObjectsCallback = func(message string, sender *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		if message != "lumark-drop" {
			return
		}
		if src, err := args.GetSource(); err != nil || !strings.HasPrefix(src, "http://"+app.appHost()+"/"+app.appToken+"/") {
			return
		}
		objs, err := args.GetAdditionalObjects()
		if err != nil || objs == nil {
			return
		}
		defer objs.Release()
		n, _ := objs.GetCount()
		for i := uint32(0); i < n; i++ {
			v, err := objs.GetValueAtIndex(i)
			if err != nil || v == nil {
				continue
			}
			f := (*edge.ICoreWebView2File)(unsafe.Pointer(v))
			if p, err := f.GetPath(); err == nil && p != "" {
				app.Open(p)
				break
			}
		}
	}
	wv.ContainsFullScreenElementChangedCallback = func(sender *edge.ICoreWebView2, _ *edge.ICoreWebView2ContainsFullScreenElementChangedEventArgs) {
		on, err := sender.GetContainsFullScreenElement()
		if err != nil {
			return
		}
		if on && !host.fullscreen {
			host.elementFS = true
			host.setFullScreen(true)
		} else if !on && host.elementFS {
			host.elementFS = false
			host.setFullScreen(false)
		}
	}
	wv.ProcessFailedCallback = func(sender *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
		kind, err := args.GetProcessFailedKind()
		if err != nil {
			return
		}
		switch kind {
		case edge.COREWEBVIEW2_PROCESS_FAILED_KIND_BROWSER_PROCESS_EXITED, edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_EXITED:
		case edge.COREWEBVIEW2_PROCESS_FAILED_KIND_FRAME_RENDER_PROCESS_EXITED: // only the HTML document died
			app.Push("onDocumentCrashed")
			return
		default: // busy with a big document, or a helper process that WebView2 restarts by itself
			return
		}
		app.mu.Lock()
		app.ready = false
		app.recovered = true
		app.mu.Unlock()
		host.run(func() { wv.Navigate(app.AppURL()) })
	}
	if !wv.Embed(hwnd) {
		messageBox(hwnd, "无法初始化 WebView2。", "Lumark", mbIconError)
		os.Exit(1)
	}
	host.wv = wv
	if s, err := wv.GetSettings(); err == nil {
		debug := os.Getenv("LUMARK_DEBUG") != ""
		_ = s.PutAreDevToolsEnabled(debug)
		_ = s.PutIsStatusBarEnabled(false)
		_ = s.PutIsZoomControlEnabled(false)
		_ = s.PutAreBrowserAcceleratorKeysEnabled(debug) // shortcuts are handled by the page (see app.js)
		_ = s.PutIsPinchZoomEnabled(false)
		_ = s.PutIsSwipeNavigationEnabled(false)
	}
	_ = wv.PutIsGeneralAutofillEnabled(false)
	_ = wv.PutIsPasswordAutosaveEnabled(false)
	host.applyTheme()
	wv.Resize()
	wv.Navigate(app.AppURL())

	if smoke != "" {
		go runSmoke(app, smoke, start)
	}

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	wv.ShuttingDown()
}

// ---------- smoke test (CI) ----------

// runSmoke drives the real UI in a Windows CI runner: LUMARK_SMOKE=<result.json> Lumark.exe <samples folder>.
func runSmoke(app *App, out, samples string) {
	done := make(chan json.RawMessage, 1)
	app.OnSmoke = func(b json.RawMessage) { done <- b }
	deadline := time.Now().Add(60 * time.Second)
	for {
		app.mu.Lock()
		ready := app.ready
		app.mu.Unlock()
		if ready || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	md, _ := json.Marshal(toJS(filepath.Join(samples, "功能演示.md")))
	html, _ := json.Marshal(toJS(filepath.Join(samples, "网页示例.html")))
	bigFile := filepath.Join(os.TempDir(), "lumark-big.html")
	defer os.Remove(bigFile)
	_ = writeBigHTML(bigFile, 200<<20) // if this fails, the check below does too
	big, _ := json.Marshal(toJS(bigFile))
	script := fmt.Sprintf(smokeJS, md, html, big)
	host.run(func() { host.wv.Eval(script) })
	var res json.RawMessage
	select {
	case res = <-done:
	case <-time.After(75 * time.Second):
		res = json.RawMessage(`{"error":"timeout"}`)
	}
	_ = os.WriteFile(out, res, 0o644)
	time.Sleep(6 * time.Second) // leave time for a screenshot
	def, _ := json.Marshal(host.SetDefaultApps())
	_ = os.WriteFile(out+".default", def, 0o644)
	time.Sleep(3 * time.Second)
	host.CloseWindow()
}

// writeBigHTML writes a page whose bulk is embedded data, like exported 3D viewers and reports.
func writeBigHTML(p string, size int) error {
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><h1 id="t">大文件</h1><script type="application/json" id="d">[`)
	for i, n := 0, 0; n < size; i++ {
		k, _ := fmt.Fprintf(w, `{"id":%d,"name":"幕墙单元","xyz":[%d.5,-10500.25,3600]},`, i, i)
		n += k
	}
	fmt.Fprint(w, "0]</script>\n<script>const D=JSON.parse(document.getElementById('d').textContent);"+
		"const h=document.createElement('h2');h.textContent='rows '+(D.length-1)+' '+D[D.length-2].name;document.body.append(h);</script>\n")
	return w.Flush()
}

const smokeJS = `(async () => {
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const r = { ua: navigator.userAgent, title: document.title, version: window.LUMARK_VERSION };
  try {
    window.Lumark.onOpenPath(%s);
    await sleep(3500);
    const doc = document.querySelector('#doc');
    r.mdH1 = (doc.querySelector('h1') || {}).textContent || '';
    r.katex = doc.querySelectorAll('.katex').length;
    r.mermaidSvg = doc.querySelectorAll('svg[id^="mmd"], .mermaid svg').length;
    r.codeBlocks = doc.querySelectorAll('pre code').length;
    const img = doc.querySelector('img[src*="sample.svg"]');
    r.imgSrc = img ? img.src : '';
    r.imgLoaded = img ? img.complete && img.naturalWidth > 0 : false;
    r.treeRows = document.querySelectorAll('#tree .row').length;
    r.tabs = document.querySelectorAll('#tabs .tab').length;
    window.Lumark.onOpenPath(%s);
    await sleep(3500);
    const f = document.querySelector('#html-wrap iframe');
    r.iframeSrc = f ? f.src : '';
    r.htmlOutline = document.querySelectorAll('#tree .outline a, #tree .outline div, #tree .outline li').length;
    r.tabs2 = document.querySelectorAll('#tabs .tab').length;
    r.winClass = document.documentElement.classList.contains('win');
    r.settingsTitle = document.querySelector('#btn-settings').title;
    window.Lumark.onMenu('settings');
    await sleep(1000);
    document.querySelector('[data-k="appIcon"][data-v="dark"]').click();
    await sleep(1000);
    r.darkIconOn = document.querySelector('[data-k="appIcon"][data-v="dark"]').classList.contains('on');
    r.defaultRow = document.querySelector('#s-default').textContent;
    await sleep(6000); // the workflow takes a screenshot of the settings page now
    const t0 = performance.now();
    window.Lumark.onOpenPath(%s);
    for (let i = 0; i < 300 && !/rows/.test(document.querySelector('#tree .outline')?.textContent || ''); i++) await sleep(100);
    r.bigMs = Math.round(performance.now() - t0);
    r.bigOutline = (document.querySelector('#tree .outline') || {}).textContent || '';
    window.Lumark.onMenu('toggleSource');
    for (let i = 0; i < 200 && !document.querySelector('#source .sl'); i++) await sleep(100);
    r.bigNote = (document.querySelector('#source .big-note') || {}).textContent || '';
    r.bigSourceLines = document.querySelectorAll('#source .sl').length;
  } catch (e) { r.error = String(e && e.stack || e); }
  await fetch('bridge', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cmd: 'smokeResult', data: r }) });
})();`
