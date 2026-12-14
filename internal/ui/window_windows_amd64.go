//go:build windows && amd64 && cgo

package ui

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/crazykivi/game-voice-reader/internal/app"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsTabStop          = 0x00010000
	cbsDropDownList    = 0x0003
	wsVScroll          = 0x00200000
	bsPushButton       = 0x00000000
	swShow             = 5
	cwUseDefault       = 0x80000000
	wmDestroy          = 0x0002
	wmClose            = 0x0010
	wmCommand          = 0x0111
	wmSetFont          = 0x0030
	cbAddString        = 0x0143
	cbSetCurSel        = 0x014E
	cbGetCurSel        = 0x0147
	bnClicked          = 0
	idStart            = 1001
	idPause            = 1002
	idJasonVoice       = 1003
	idLuciaVoice       = 1004
	idJasonPreview     = 1005
	idLuciaPreview     = 1006
	idApply            = 1007
	idSelectRegion      = 1008
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassEx  = user32.NewProc("RegisterClassExW")
	procCreateWindowEx   = user32.NewProc("CreateWindowExW")
	procDefWindowProc    = user32.NewProc("DefWindowProcW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procGetMessage       = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procSendMessage      = user32.NewProc("SendMessageW")
	procSetWindowText    = user32.NewProc("SetWindowTextW")
	procMessageBox       = user32.NewProc("MessageBoxW")
	procGetStockObject   = syscall.NewLazyDLL("gdi32.dll").NewProc("GetStockObject")
	procGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
)

var windowCallback = syscall.NewCallback(windowProc)

var activeState *windowState

type point struct{ X, Y int32 }
type message struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Point   point
	Private uint32
}
type windowClass struct {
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
	IconSmall  uintptr
}

type windowState struct {
	application *app.Application
	window      uintptr
	jason       uintptr
	lucia       uintptr
	status      uintptr
	font        uintptr
}

func Run(application *app.Application) error {
	if application == nil {
		return fmt.Errorf("application is not initialized")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	instance, _, callErr := procGetModuleHandle.Call(0)
	if instance == 0 {
		return fmt.Errorf("GetModuleHandleW: %v", callErr)
	}
	className, _ := syscall.UTF16PtrFromString("GameVoiceReaderWindow")
	title, _ := syscall.UTF16PtrFromString("Game Voice Reader")
	class := windowClass{
		Size:       uint32(unsafe.Sizeof(windowClass{})),
		WndProc:    windowCallback,
		Instance:   instance,
		Background: 6,
		ClassName:  className,
	}
	if atom, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return fmt.Errorf("RegisterClassExW: %v", err)
	}

	state := &windowState{application: application}
	activeState = state
	hwnd, _, err := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow,
		cwUseDefault, cwUseDefault, 440, 360,
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		activeState = nil
		return fmt.Errorf("CreateWindowExW: %v", err)
	}
	state.window = hwnd
	state.font, _, _ = procGetStockObject.Call(17)
	createControls(state)
	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)

	var msg message
	for {
		result, _, getErr := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) == -1 {
			activeState = nil
			return fmt.Errorf("GetMessageW: %v", getErr)
		}
		if result == 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	activeState = nil
	return nil
}

func createControls(s *windowState) {
	addControl(s, "STATIC", "Захват субтитров", 20, 16, 380, 24, 0, 0)
	addControl(s, "BUTTON", "Выбрать область экрана", 20, 46, 380, 30, idSelectRegion, wsTabStop|bsPushButton)
	addControl(s, "STATIC", "Голос Джейсона", 20, 94, 150, 22, 0, 0)
	s.jason = addControl(s, "COMBOBOX", "", 180, 90, 90, 180, idJasonVoice, wsTabStop|cbsDropDownList|wsVScroll)
	addControl(s, "BUTTON", "Прослушать", 285, 90, 115, 28, idJasonPreview, wsTabStop|bsPushButton)
	addControl(s, "STATIC", "Голос Люсии", 20, 138, 150, 22, 0, 0)
	s.lucia = addControl(s, "COMBOBOX", "", 180, 134, 90, 180, idLuciaVoice, wsTabStop|cbsDropDownList|wsVScroll)
	addControl(s, "BUTTON", "Прослушать", 285, 134, 115, 28, idLuciaPreview, wsTabStop|bsPushButton)
	addControl(s, "BUTTON", "Применить голоса", 180, 178, 220, 30, idApply, wsTabStop|bsPushButton)
	addControl(s, "BUTTON", "Запустить", 20, 228, 180, 36, idStart, wsTabStop|bsPushButton)
	addControl(s, "BUTTON", "Пауза", 220, 228, 180, 36, idPause, wsTabStop|bsPushButton)
	s.status = addControl(s, "STATIC", "Область захвата пока не выбрана", 20, 282, 390, 24, 0, 0)

	config := s.application.Voices.Snapshot()
	for id := 0; id < 10; id++ {
		label, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Голос %02d", id))
		procSendMessage.Call(s.jason, cbAddString, 0, uintptr(unsafe.Pointer(label)))
		procSendMessage.Call(s.lucia, cbAddString, 0, uintptr(unsafe.Pointer(label)))
	}
	procSendMessage.Call(s.jason, cbSetCurSel, uintptr(config.ProtagonistVoices["jason"]), 0)
	procSendMessage.Call(s.lucia, cbSetCurSel, uintptr(config.ProtagonistVoices["lucia"]), 0)
}

func addControl(s *windowState, className, text string, x, y, width, height, id int, style uintptr) uintptr {
	class, _ := syscall.UTF16PtrFromString(className)
	value, _ := syscall.UTF16PtrFromString(text)
	hwnd, _, _ := procCreateWindowEx.Call(
		0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(value)),
		wsChild|wsVisible|style, uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		s.window, uintptr(id), 0, 0,
	)
	if hwnd != 0 && s.font != 0 {
		procSendMessage.Call(hwnd, wmSetFont, s.font, 1)
	}
	return hwnd
}

func windowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	s := activeState
	switch msg {
	case wmCommand:
		if s != nil && uint16(wParam>>16) == bnClicked {
			switch uint16(wParam) {
			case idSelectRegion:
				region, err := SelectRegion()
				if err != nil {
					showError(hwnd, err.Error())
					return 0
				}
				settings := s.application.Settings
				settings.Region = region
				if err := s.application.SaveSettings(settings); err != nil {
					showError(hwnd, err.Error())
					return 0
				}
				setText(s.status, fmt.Sprintf("Область: %d×%d px", region.Width, region.Height))
			case idStart:
				settings := s.application.Settings
				if !settings.Region.Valid() {
					showError(hwnd, "Сначала выберите область экрана. Выбор области будет добавлен следующим этапом.")
					return 0
				}
				if err := s.application.Controller.Start(settings.Region, durationMillis(settings.CaptureMillis)); err != nil {
					showError(hwnd, err.Error())
				} else {
					setText(s.status, "Захват и распознавание запущены")
				}
			case idPause:
				s.application.Controller.Pause()
				if s.application.Player != nil {
					s.application.Player.StopAll()
				}
				setText(s.status, "Захват приостановлен")
			case idJasonPreview:
				preview(s, s.jason)
			case idLuciaPreview:
				preview(s, s.lucia)
			case idApply:
				jason := int(sendResult(s.jason, cbGetCurSel))
				lucia := int(sendResult(s.lucia, cbGetCurSel))
				if jason < 0 || lucia < 0 {
					showError(hwnd, "Выберите оба голоса.")
					return 0
				}
				if err := s.application.ApplyVoice("Jason", jason); err != nil {
					showError(hwnd, err.Error())
					return 0
				}
				if err := s.application.ApplyVoice("Lucia", lucia); err != nil {
					showError(hwnd, err.Error())
					return 0
				}
				setText(s.status, "Голоса сохранены рядом с приложением")
			}
		}
		return 0
	case wmClose:
		if s != nil {
			s.application.Close()
		}
		procPostQuitMessage.Call(0)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return result
}

func preview(s *windowState, combo uintptr) {
	id := int(sendResult(combo, cbGetCurSel))
	if id < 0 || id > 9 {
		showError(s.window, "Выберите голос для предпрослушивания.")
		return
	}
	go func() {
		if err := s.application.PreviewVoice(id); err != nil {
			showError(s.window, err.Error())
		}
	}()
}

func sendResult(hwnd uintptr, messageID uintptr) uintptr {
	result, _, _ := procSendMessage.Call(hwnd, messageID, 0, 0)
	return result
}

func setText(hwnd uintptr, value string) {
	text, _ := syscall.UTF16PtrFromString(value)
	procSetWindowText.Call(hwnd, uintptr(unsafe.Pointer(text)))
}

func showError(hwnd uintptr, value string) {
	message, _ := syscall.UTF16PtrFromString(value)
	title, _ := syscall.UTF16PtrFromString("Game Voice Reader")
	procMessageBox.Call(hwnd, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
}

func durationMillis(value int) time.Duration {
	return time.Duration(value) * time.Millisecond
}
