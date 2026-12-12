//go:build windows

package webviewui

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The test makes a plain window and checks that fixWindowSize keeps it at
// the size it was given: the frame that resizes it is taken away and every
// resize is clamped to that size.
func TestFixWindowSizeKeepsTheWindow(t *testing.T) {
	hwnd := createTestWindow(t, 1080, 720)
	defer pDestroyWindow.Call(hwnd)

	installCloseHandler(hwnd, false)
	fixWindowSize(hwnd)

	style, _, _ := pGetWindowLongPtrW.Call(hwnd, uintptr(gwlStyle))
	if style&wsThickFrame != 0 {
		t.Error("the window can still be resized by dragging its border")
	}
	if style&wsMaximizeBox != 0 {
		t.Error("the window can still be maximized")
	}

	var box rect
	if ret, _, _ := pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&box))); ret == 0 {
		t.Fatal("read the size of the window")
	}
	if width := box.right - box.left; width != 1080 {
		t.Errorf("the window is %d wide, want 1080", width)
	}
	if height := box.bottom - box.top; height != 720 {
		t.Errorf("the window is %d high, want 720", height)
	}

	// Every way of resizing the window is clamped to that size.
	info := minMaxInfo{}
	pSendMessageW.Call(hwnd, wmGetMinMaxInfo, 0, uintptr(unsafe.Pointer(&info)))
	if info.minTrackSize.x != 1080 || info.maxTrackSize.x != 1080 {
		t.Errorf("the window may be resized to %d..%d wide, want a fixed 1080",
			info.minTrackSize.x, info.maxTrackSize.x)
	}
	if info.minTrackSize.y != 720 || info.maxTrackSize.y != 720 {
		t.Errorf("the window may be resized to %d..%d high, want a fixed 720",
			info.minTrackSize.y, info.maxTrackSize.y)
	}
}

// The styles and the calls the test needs.
const (
	// wsOverlappedWindow is the style of a window with a title bar, a
	// border and a resizable frame.
	wsOverlappedWindow = 0x00CF0000
	// csHRedraw and csVRedraw are the styles of a window class.
	csHRedraw = 0x0002
	csVRedraw = 0x0001
)

var (
	pRegisterClassExW = user32.NewProc("RegisterClassExW")
	pCreateWindowExW  = user32.NewProc("CreateWindowExW")
	pDefWindowProcW   = user32.NewProc("DefWindowProcW")
	pSendMessageW     = user32.NewProc("SendMessageW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pGetModuleHandleW = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
)

// windowClassEx is the Win32 WNDCLASSEX structure.
type windowClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

// testWndProc is the window procedure of the window of the test.
var testWndProc = windows.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
	out, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return out
})

// createTestWindow makes a window of the given size.
func createTestWindow(t *testing.T, width, height int32) uintptr {
	t.Helper()
	className, err := windows.UTF16PtrFromString("sshTunnelTestWindow")
	if err != nil {
		t.Fatalf("the name of the class: %v", err)
	}
	module, _, _ := pGetModuleHandleW.Call(0)
	class := windowClassEx{
		size:      uint32(unsafe.Sizeof(windowClassEx{})),
		style:     csHRedraw | csVRedraw,
		wndProc:   testWndProc,
		instance:  module,
		className: className,
	}
	if atom, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		t.Fatalf("register the class of the window: %v", err)
	}
	hwnd, _, err := pCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		wsOverlappedWindow,
		100, 100,
		uintptr(width), uintptr(height),
		0,
		0,
		module,
		0,
	)
	if hwnd == 0 {
		t.Fatalf("create the window: %v", err)
	}
	return hwnd
}
