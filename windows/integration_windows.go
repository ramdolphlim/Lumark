//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shlwapi               = windows.NewLazySystemDLL("shlwapi.dll")
	ole32                 = windows.NewLazySystemDLL("ole32.dll")
	pAssocQueryStringW    = shlwapi.NewProc("AssocQueryStringW")
	pSHChangeNotify       = shell32.NewProc("SHChangeNotify")
	pCoCreateInstance     = ole32.NewProc("CoCreateInstance")
	mdExts                = []string{".md", ".markdown"}
	htmlExts              = []string{".html", ".htm"}
	progIDs               = map[string]string{".md": "Lumark.Markdown", ".markdown": "Lumark.Markdown", ".html": "Lumark.HTML", ".htm": "Lumark.HTML"}
	shellLinkCLSID        = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	shellLinkIID          = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	persistFileIID        = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	fileExtsKey           = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\`
	previousDefaultValue  = "Lumark.Previous" // read by the uninstaller
	defaultAppsSettingURL = "ms-settings:defaultapps?registeredAppUser=Lumark"
)

// ---------- default app for .md / .html ----------

func assocString(ext string, what uintptr) string {
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	hr, _, _ := pAssocQueryStringW.Call(0, what, uintptr(unsafe.Pointer(u16(ext))), uintptr(unsafe.Pointer(u16("open"))),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if hr != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func opensWithUs(exts []string) bool {
	exe, _ := os.Executable()
	for _, e := range exts {
		if !strings.EqualFold(assocString(e, 2), exe) { // ASSOCSTR_EXECUTABLE
			return false
		}
	}
	return true
}

func (h *winHost) DefaultApps() map[string]any {
	return map[string]any{
		"md": opensWithUs(mdExts), "html": opensWithUs(htmlExts),
		"mdApp": assocString(".md", 4), "htmlApp": assocString(".html", 4), // ASSOCSTR_FRIENDLYAPPNAME
	}
}

func setReg(key, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}

func hasUserChoice(ext string) bool {
	for _, n := range []string{"UserChoice", "UserChoiceLatest"} {
		if k, err := registry.OpenKey(registry.CURRENT_USER, fileExtsKey+ext+`\`+n, registry.QUERY_VALUE); err == nil {
			k.Close()
			return true
		}
	}
	return false
}

// SetDefaultApps registers Lumark with Windows and becomes the default wherever the user has not chosen an app yet.
// An existing choice is protected by Windows and can only be changed by the user, so for those we open
// Lumark's page in Settings → Default apps.
func (h *winHost) SetDefaultApps() map[string]any {
	exe, err := os.Executable()
	if err == nil {
		err = registerFileTypes(exe)
	}
	if err != nil {
		s := h.DefaultApps()
		s["error"] = "无法写入注册表：" + err.Error()
		return s
	}
	for ext, id := range progIDs {
		if hasUserChoice(ext) {
			continue
		}
		key := `Software\Classes\` + ext
		k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			continue
		}
		if old, _, err := k.GetStringValue(""); err == nil && old != id {
			_ = k.SetStringValue(previousDefaultValue, old)
		}
		_ = k.SetStringValue("", id)
		k.Close()
	}
	pSHChangeNotify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED
	s := h.DefaultApps()
	if s["md"] != true || s["html"] != true {
		s["needsSettings"] = true
		shellOpen(defaultAppsSettingURL)
	}
	return s
}

func registerFileTypes(exe string) error {
	open := `"` + exe + `" "%1"`
	const caps = `Software\Lumark\Capabilities`
	vals := [][3]string{
		{`Software\Classes\Lumark.Markdown`, "", "Markdown 文档"},
		{`Software\Classes\Lumark.Markdown\DefaultIcon`, "", exe + ",0"},
		{`Software\Classes\Lumark.Markdown\shell\open\command`, "", open},
		{`Software\Classes\Lumark.HTML`, "", "HTML 文档"},
		{`Software\Classes\Lumark.HTML\DefaultIcon`, "", exe + ",0"},
		{`Software\Classes\Lumark.HTML\shell\open\command`, "", open},
		{caps, "ApplicationName", "Lumark"},
		{caps, "ApplicationDescription", "轻量 Markdown / HTML 阅读器"},
		{caps, "ApplicationIcon", exe + ",0"},
		{`Software\RegisteredApplications`, "Lumark", caps},
	}
	for ext, id := range progIDs {
		vals = append(vals, [3]string{caps + `\FileAssociations`, ext, id},
			[3]string{`Software\Classes\` + ext + `\OpenWithProgids`, id, ""})
	}
	for _, v := range vals {
		if err := setReg(v[0], v[1], v[2]); err != nil {
			return err
		}
	}
	return nil
}

// ---------- light / dark app icon ----------

// Icon groups in Lumark.exe (winres.json): #1 light, #2 dark.
func iconID(dark bool) uintptr {
	if dark {
		return 2
	}
	return 1
}

func loadAppIcon(dark bool, px int) uintptr {
	inst, _, _ := pGetModuleHandleW.Call(0)
	r, _, _ := pLoadImageW.Call(inst, iconID(dark), 1, uintptr(px), uintptr(px), 0)
	return r
}

// SetAppIcon changes the window / taskbar icon now and the icon of Lumark's shortcuts.
func (h *winHost) SetAppIcon(dark bool) bool {
	h.run(func() {
		dpi := dpiOf(h.hwnd)
		for which, px := range []int{16, 48} { // ICON_SMALL, ICON_BIG
			if ic := loadAppIcon(dark, px*dpi/96); ic != 0 {
				old, _, _ := pSendMessageW.Call(h.hwnd, 0x0080, uintptr(which), ic) // WM_SETICON
				if old != 0 && h.ownIcons {
					pDestroyIcon.Call(old)
				}
			}
		}
		h.ownIcons = true
	})
	return updateShortcutIcons(int(iconID(dark)) - 1)
}

var pDestroyIcon = user32.NewProc("DestroyIcon")

func comCall(obj uintptr, method int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(method)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// updateShortcutIcons points existing Lumark shortcuts (Start menu, desktop, pinned to the taskbar) at the icon index.
func updateShortcutIcons(index int) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == syscall.Errno(1) {
		defer windows.CoUninitialize()
	}
	var links []string
	for _, f := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_Desktop} {
		if d, err := windows.KnownFolderPath(f, 0); err == nil {
			links = append(links, filepath.Join(d, "Lumark.lnk"))
		}
	}
	links = append(links, filepath.Join(os.Getenv("APPDATA"), `Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar\Lumark.lnk`))
	ok := true
	for _, l := range links {
		if _, err := os.Stat(l); err == nil {
			ok = setShortcutIcon(l, exe, index) && ok
		}
	}
	return ok
}

func setShortcutIcon(lnk, exe string, index int) bool {
	var link, file uintptr
	if hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&shellLinkCLSID)), 0, 1, uintptr(unsafe.Pointer(&shellLinkIID)), uintptr(unsafe.Pointer(&link))); hr != 0 || link == 0 {
		return false
	}
	defer comCall(link, 2)
	if comCall(link, 0, uintptr(unsafe.Pointer(&persistFileIID)), uintptr(unsafe.Pointer(&file))) != 0 || file == 0 {
		return false
	}
	defer comCall(file, 2)
	name := u16(lnk)
	if comCall(file, 5, uintptr(unsafe.Pointer(name)), 2) != 0 { // IPersistFile::Load, STGM_READWRITE
		return false
	}
	buf := make([]uint16, 1024)
	comCall(link, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0) // IShellLinkW::GetPath
	if !strings.EqualFold(windows.UTF16ToString(buf), exe) {
		return true // someone else's shortcut
	}
	var cur int32
	comCall(link, 16, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&cur))) // GetIconLocation
	if int(cur) == index && strings.EqualFold(windows.UTF16ToString(buf), exe) {
		return true
	}
	if comCall(link, 17, uintptr(unsafe.Pointer(u16(exe))), uintptr(index)) != 0 { // SetIconLocation
		return false
	}
	if comCall(file, 6, uintptr(unsafe.Pointer(name)), 1) != 0 { // IPersistFile::Save
		return false
	}
	pSHChangeNotify.Call(0x00002000, 0x0005, uintptr(unsafe.Pointer(name)), 0) // SHCNE_UPDATEITEM, SHCNF_PATHW
	return true
}
