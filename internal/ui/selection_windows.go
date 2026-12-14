//go:build windows && amd64 && cgo

package ui

import (
	"errors"
	"fmt"
	"image"
	"syscall"
	"unsafe"

	"github.com/crazykivi/game-voice-reader/internal/appsettings"
	"github.com/crazykivi/game-voice-reader/internal/capture"
)

const (
	selectorWMClose = 0x0010
	selectorWMDestroy = 0x0002
	selectorWMLButtonDown = 0x0201
	selectorWMLButtonUp = 0x0202
	selectorWMMouseMove = 0x0200
	selectorWMKeyDown = 0x0100
	selectorWMPaint = 0x000F
	selectorWSVisible = 0x10000000
	selectorWSPopup = 0x80000000
	selectorWSExTopmost = 0x00000008
	selectorWSExLayered = 0x00080000
	selectorWSExToolWindow = 0x00000080
	selectorLWAAlpha = 0x00000002
	selectorSMXVirtualScreen = 76
	selectorSMYVirtualScreen = 77
	selectorSMCXVirtualScreen = 78
	selectorSMCYVirtualScreen = 79
	selectorIDCcross = 32515
)

var (
	selectorUser32 = syscall.NewLazyDLL("user32.dll")
	selectorGDI32 = syscall.NewLazyDLL("gdi32.dll")
	selectorRegisterClass = selectorUser32.NewProc("RegisterClassExW")
	selectorCreateWindow = selectorUser32.NewProc("CreateWindowExW")
	selectorDefWindowProc = selectorUser32.NewProc("DefWindowProcW")
	selectorGetMessage = selectorUser32.NewProc("GetMessageW")
	selectorDispatchMessage = selectorUser32.NewProc("DispatchMessageW")
	selectorTranslateMessage = selectorUser32.NewProc("TranslateMessage")
	selectorPostQuit = selectorUser32.NewProc("PostQuitMessage")
	selectorSetLayered = selectorUser32.NewProc("SetLayeredWindowAttributes")
	selectorSetCapture = selectorUser32.NewProc("SetCapture")
	selectorReleaseCapture = selectorUser32.NewProc("ReleaseCapture")
	selectorGetCursorPos = selectorUser32.NewProc("GetCursorPos")
	selectorScreenToClient = selectorUser32.NewProc("ScreenToClient")
	selectorGetDC = selectorUser32.NewProc("GetDC")
	selectorReleaseDC = selectorUser32.NewProc("ReleaseDC")
	selectorDrawFocusRect = selectorUser32.NewProc("DrawFocusRect")
	selectorGetSystemMetrics = selectorUser32.NewProc("GetSystemMetrics")
	selectorLoadCursor = selectorUser32.NewProc("LoadCursorW")
	selectorBeginPaint = selectorUser32.NewProc("BeginPaint")
	selectorEndPaint = selectorUser32.NewProc("EndPaint")
	selectorFillRect = selectorUser32.NewProc("FillRect")
	selectorCreateSolidBrush = selectorGDI32.NewProc("CreateSolidBrush")
	selectorDeleteObject = selectorGDI32.NewProc("DeleteObject")
)

type selectorPoint struct { X, Y int32 }
type selectorRect struct { Left, Top, Right, Bottom int32 }
type selectorMessage struct {
	HWnd uintptr
	Message uint32
	WParam uintptr
	LParam uintptr
	Time uint32
	Point selectorPoint
	Private uint32
}
type selectorClass struct {
	Size uint32
	Style uint32
	WndProc uintptr
	ClsExtra int32
	WndExtra int32
	Instance uintptr
	Icon uintptr
	Cursor uintptr
	Background uintptr
	MenuName *uint16
	ClassName *uint16
	IconSmall uintptr
}
type selectorPaint struct {
	DC uintptr
	Erase int32
	Paint selectorRect
	Restore int32
	IncUpdate int32
	Reserved [32]byte
}
type selectorState struct {
	window uintptr
	origin selectorPoint
	start selectorPoint
	current selectorPoint
	selecting bool
	finished bool
	cancelled bool
	result appsettings.Region
}
var activeSelector *selectorState
var selectorCallback = syscall.NewCallback(selectorWindowProc)

func SelectRegion() (appsettings.Region, error) {
	displays, err := capture.New().Displays()
	if err != nil { return appsettings.Region{}, err }
	left, top := int32(0), int32(0)
	right, bottom := int32(0), int32(0)
	for i, display := range displays {
		b := display.Bounds
		if i == 0 || int32(b.Min.X) < left { left = int32(b.Min.X) }
		if i == 0 || int32(b.Min.Y) < top { top = int32(b.Min.Y) }
		if i == 0 || int32(b.Max.X) > right { right = int32(b.Max.X) }
		if i == 0 || int32(b.Max.Y) > bottom { bottom = int32(b.Max.Y) }
	}
	instance, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	className, _ := syscall.UTF16PtrFromString("GameVoiceReaderSelector")
	class := selectorClass{Size:uint32(unsafe.Sizeof(selectorClass{})), WndProc:selectorCallback, Instance:instance, ClassName:className}
	if atom, _, callErr := selectorRegisterClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 && callErr != syscall.Errno(1410) {
		return appsettings.Region{}, fmt.Errorf("register selection window: %v", callErr)
	}
	state := &selectorState{origin:selectorPoint{X:left,Y:top}}
	activeSelector = state
	hwnd, _, callErr := selectorCreateWindow.Call(
		selectorWSExTopmost|selectorWSExLayered|selectorWSExToolWindow,
		uintptr(unsafe.Pointer(className)),
		0,
		selectorWSPopup|selectorWSVisible,
		uintptr(int64(left)), uintptr(int64(top)), uintptr(right-left), uintptr(bottom-top),
		0,0,instance,0,
	)
	if hwnd == 0 { activeSelector=nil; return appsettings.Region{}, fmt.Errorf("create selection overlay: %v",callErr) }
	state.window = hwnd
	selectorSetLayered.Call(hwnd,0,uintptr(0x80000000|0x000000),selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x80000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x80000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	selectorSetLayered.Call(hwnd,0,0x00000000|0x000000,selectorLWAAlpha)
	var msg selectorMessage
	for !state.finished {
		result, _, _ := selectorGetMessage.Call(uintptr(unsafe.Pointer(&msg)),0,0,0)
		if result <= 0 { break }
		selectorTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		selectorDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	activeSelector=nil
	if state.cancelled { return appsettings.Region{}, errors.New("selection cancelled") }
	if !state.result.Valid() { return appsettings.Region{}, errors.New("select a non-empty screen region") }
	rect := image.Rect(state.result.X,state.result.Y,state.result.X+state.result.Width,state.result.Y+state.result.Height)
	for _, display := range displays {
		if rect.Min.X >= display.Bounds.Min.X && rect.Min.Y >= display.Bounds.Min.Y && rect.Max.X <= display.Bounds.Max.X && rect.Max.Y <= display.Bounds.Max.Y {
			return state.result,nil
		}
	}
	return appsettings.Region{}, capture.ErrRegionOutsideDisplay
}

func selectorWindowProc(hwnd uintptr, msg uint32, wParam,lParam uintptr) uintptr {
	s:=activeSelector
	switch msg {
	case selectorWMLButtonDown:
		if s!=nil {
			s.start=selectorPoint{X:int32(int16(lParam)),Y:int32(int16(lParam>>16))}
			s.current=s.start
			s.selecting=true
			selectorSetCapture.Call(hwnd)
		}
		return 0
	case selectorWMMouseMove:
		if s!=nil && s.selecting {
			old:=selectorRect{Left:min32(s.start.X,s.current.X),Top:min32(s.start.Y,s.current.Y),Right:max32(s.start.X,s.current.X),Bottom:max32(s.start.Y,s.current.Y)}
			dc,_,_:=selectorGetDC.Call(hwnd); selectorDrawFocusRect.Call(dc,uintptr(unsafe.Pointer(&old)))
			s.current=selectorPoint{X:int32(int16(lParam)),Y:int32(int16(lParam>>16))}
			next:=selectorRect{Left:min32(s.start.X,s.current.X),Top:min32(s.start.Y,s.current.Y),Right:max32(s.start.X,s.current.X),Bottom:max32(s.start.Y,s.current.Y)}
			selectorDrawFocusRect.Call(dc,uintptr(unsafe.Pointer(&next))); selectorReleaseDC.Call(hwnd,dc)
		}
		return 0
	case selectorWMLButtonUp:
		if s!=nil && s.selecting {
			s.current=selectorPoint{X:int32(int16(lParam)),Y:int32(int16(lParam>>16))}
			selectorReleaseCapture.Call()
			x:=min32(s.start.X,s.current.X)+s.origin.X
			y:=min32(s.start.Y,s.current.Y)+s.origin.Y
			w:=abs32(s.current.X-s.start.X); h:=abs32(s.current.Y-s.start.Y)
			s.result=appsettings.Region{X:int(x),Y:int(y),Width:int(w),Height:int(h)}
			s.finished=true
			selectorPostQuit.Call(0)
		}
		return 0
	case selectorWMKeyDown:
		if s!=nil && wParam==0x1B { s.cancelled=true; s.finished=true; selectorPostQuit.Call(0) }
		return 0
	case selectorWMClose, selectorWMDestroy:
		if s!=nil { s.cancelled=true; s.finished=true }
		selectorPostQuit.Call(0); return 0
	case selectorWMPaint:
		var paint selectorPaint
		dc,_,_:=selectorBeginPaint.Call(hwnd,uintptr(unsafe.Pointer(&paint)))
		brush,_,_:=selectorCreateSolidBrush.Call(0x00202020)
		selectorFillRect.Call(dc,uintptr(unsafe.Pointer(&paint.Paint)),brush)
		selectorDeleteObject.Call(brush)
		selectorEndPaint.Call(hwnd,uintptr(unsafe.Pointer(&paint)))
		return 0
	}
	result,_,_:=selectorDefWindowProc.Call(hwnd,uintptr(msg),wParam,lParam)
	return result
}
func min32(a,b int32) int32 { if a<b{return a}; return b }
func max32(a,b int32) int32 { if a>b{return a}; return b }
func abs32(v int32) int32 { if v<0{return -v}; return v }
