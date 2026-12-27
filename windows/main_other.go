//go:build !windows

// Development mode: runs the same core (server, bridge, file access, watching) without a window,
// so the Windows logic can be exercised in any browser on macOS / Linux:
//
//	go run . [-web ../web] [-platform windows] [path]
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ncruces/zenity"
)

type devHost struct{}

var devDefault bool

func (devHost) DefaultApps() map[string]any {
	return map[string]any{"md": devDefault, "html": devDefault, "mdApp": "记事本", "htmlApp": "Microsoft Edge"}
}
func (h devHost) SetDefaultApps() map[string]any {
	fmt.Println("[host] setDefaultApps")
	devDefault = true
	return h.DefaultApps()
}
func (devHost) SetAppIcon(dark bool) bool { fmt.Println("[host] setAppIcon dark =", dark); return true }

func (devHost) PickOpen() string {
	p, _ := zenity.SelectFile(zenity.Title("打开文件"))
	return p
}
func (devHost) PickFolder() string {
	p, _ := zenity.SelectFile(zenity.Title("选择文件夹"), zenity.Directory())
	return p
}
func (devHost) CloseWindow()            { fmt.Println("[host] closeWindow") }
func (devHost) ToggleFullScreen()       { fmt.Println("[host] toggleFullScreen") }
func (devHost) ExitFullScreen()         { fmt.Println("[host] exitFullScreen") }
func (devHost) SetAppearance(m string)  { fmt.Println("[host] setAppearance", m) }
func (devHost) SetTitle(t string)       { fmt.Println("[host] title:", t) }
func (devHost) SystemDark() bool        { return false }
func (devHost) OpenExternal(u string)   { fmt.Println("[host] openExternal", u) }
func (devHost) OpenWithSystem(p string) { fmt.Println("[host] openWithSystem", p) }
func (devHost) Reveal(p string)         { _ = exec.Command("open", "-R", p).Start() }

func main() {
	webDir := flag.String("web", "", "serve the UI from this folder instead of the embedded copy")
	platform := flag.String("platform", "dev", "platform reported to the UI (dev | windows)")
	flag.Parse()
	web := embeddedWeb()
	if *webDir != "" {
		web = os.DirFS(*webDir)
	}
	app := NewApp(devHost{}, web, version, *platform)
	if p := flag.Arg(0); p != "" {
		abs, _ := filepath.Abs(p)
		app.Open(abs)
	}
	if err := app.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(app.AppURL())
	select {}
}
