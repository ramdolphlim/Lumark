//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassExW                        = user32.NewProc("RegisterClassExW")
	pCreateWindowExW                         = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                          = user32.NewProc("DefWindowProcW")
	pDestroyWindow                           = user32.NewProc("DestroyWindow")
	pShowWindow                              = user32.NewProc("ShowWindow")
	pUpdateWindow                            = user32.NewProc("UpdateWindow")
	pGetMessageW                             = user32.NewProc("GetMessageW")
	pTranslateMessage                        = user32.NewProc("TranslateMessage")
	pDispatchMessageW                        = user32.NewProc("DispatchMessageW")
	pPostMessageW                            = user32.NewProc("PostMessageW")
	pSendMessageW                            = user32.NewProc("SendMessageW")
	pPostQuitMessage                         = user32.NewProc("PostQuitMessage")
	pSetWindowTextW                          = user32.NewProc("SetWindowTextW")
	pLoadCursorW                             = user32.NewProc("LoadCursorW")
	pLoadImageW                              = user32.NewProc("LoadImageW")
	pGetSystemMetrics                        = user32.NewProc("GetSystemMetrics")
	pGetWindowLongPtrW                       = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtrW                       = user32.NewProc("SetWindowLongPtrW")
	pSetWindowPos                            = user32.NewProc("SetWindowPos")
	pGetWindowPlacement                      = user32.NewProc("GetWindowPlacement")
	pSetWindowPlacement                      = user32.NewProc("SetWindowPlacement")
	pMonitorFromWindow                       = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW                         = user32.NewProc("GetMonitorInfoW")
	pGetDpiForWindow                         = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem                         = user32.NewProc("GetDpiForSystem")
	pFindWindowW                             = user32.NewProc("FindWindowW")
	pSetForegroundWindow                     = user32.NewProc("SetForegroundWindow")
	pIsIconic                                = user32.NewProc("IsIconic")
	pMessageBoxW                             = user32.NewProc("MessageBoxW")
	pCreateSolidBrush                        = gdi32.NewProc("CreateSolidBrush")
	pDwmSetWindowAttribute                   = dwmapi.NewProc("DwmSetWindowAttribute")
	pShellExecuteW                           = shell32.NewProc("ShellExecuteW")
	pILCreateFromPathW                       = shell32.NewProc("ILCreateFromPathW")
	pILFree                                  = shell32.NewProc("ILFree")
	pSHOpenFolderAndSelect                   = shell32.NewProc("SHOpenFolderAndSelectItems")
	pGetModuleHandleW                        = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW                            = kernel32.NewProc("CreateMutexW")
	pSetCurrentProcessExplicitAppUserModelID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsVisible          = 0x10000000
	cwUseDefault       = 0x80000000

	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmSetFocus      = 0x0007
	wmClose         = 0x0010
	wmSettingChange = 0x001A
	wmGetMinMaxInfo = 0x0024
	wmCopyData      = 0x004A
	wmDpiChanged    = 0x02E0
	wmApp           = 0x8000
	wmRunQueue      = wmApp + 1

	swShowNormal    = 1
	swShowMaximized = 3
	swShow          = 5
	swRestore       = 9

	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoZOrder      = 0x0004
	swpFrameChanged  = 0x0020
	swpNoOwnerZOrder = 0x0200

	gwlStyle = -16

	mbOK          = 0x00000000
	mbYesNo       = 0x00000004
	mbIconError   = 0x00000010
	mbIconWarning = 0x00000030
	idYes         = 6

	copyDataOpenPath = 0x4C4D4B31 // "LMK1"
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type windowPlacement struct {
	Length     uint32
	Flags      uint32
	ShowCmd    uint32
	MinPos     point
	MaxPos     point
	NormalRect rect
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type minMaxInfo struct {
	Reserved     point
	MaxSize      point
	MaxPosition  point
	MinTrackSize point
	MaxTrackSize point
}

type copyDataStruct struct {
	Data  uintptr
	Bytes uint32
	Ptr   uintptr
}

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func messageBox(hwnd uintptr, text, caption string, flags uintptr) int {
	r, _, _ := pMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(caption))), flags)
	return int(r)
}

func shellOpen(target string) {
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(target))), 0, 0, swShowNormal)
}

// revealInExplorer opens the containing folder with the item selected.
func revealInExplorer(p string) {
	pidl, _, _ := pILCreateFromPathW.Call(uintptr(unsafe.Pointer(u16(p))))
	if pidl == 0 {
		return
	}
	pSHOpenFolderAndSelect.Call(pidl, 0, 0, 0)
	pILFree.Call(pidl)
}

func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// colorref converts #RRGGBB to a Win32 COLORREF (0x00BBGGRR).
func colorref(r, g, b uint8) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

// applyTitleBar matches the native title bar to the app's light / dark background.
func applyTitleBar(hwnd uintptr, dark bool) {
	v := int32(0)
	if dark {
		v = 1
	}
	pDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&v)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	var caption, text uint32
	if dark {
		caption, text = uint32(colorref(0x26, 0x26, 0x24)), uint32(colorref(0xEC, 0xEA, 0xE3))
	} else {
		caption, text = uint32(colorref(0xFA, 0xF9, 0xF5)), uint32(colorref(0x3D, 0x3D, 0x3A))
	}
	pDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&caption)), 4) // DWMWA_CAPTION_COLOR (Windows 11)
	pDwmSetWindowAttribute.Call(hwnd, 36, uintptr(unsafe.Pointer(&text)), 4)    // DWMWA_TEXT_COLOR
}

func dpiOf(hwnd uintptr) int {
	if pGetDpiForWindow.Find() == nil && hwnd != 0 {
		if r, _, _ := pGetDpiForWindow.Call(hwnd); r != 0 {
			return int(r)
		}
	}
	if pGetDpiForSystem.Find() == nil {
		if r, _, _ := pGetDpiForSystem.Call(); r != 0 {
			return int(r)
		}
	}
	return 96
}
