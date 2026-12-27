package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	executionContinuous = 0x80000000
	executionSystem     = 0x00000001
	boxOK               = 0x0
	boxYesNo            = 0x4
	boxWarning          = 0x30
	boxInformation      = 0x40
	answerYes           = 6
	showNormal          = 1
	showRestore         = 9
	mutexName           = `Local\SismoInstanciaUnica`
)

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procSetExecutionState   = kernel32.NewProc("SetThreadExecutionState")
	procFindWindow          = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procIsIconic            = user32.NewProc("IsIconic")
)

func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

func RelaunchElevated() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	verb, file, args := windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(path), windows.StringToUTF16Ptr("--reabrir")
	if err := windows.ShellExecute(0, verb, file, args, nil, showNormal); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("a permissão de administrador não foi concedida")
		}
		return err
	}
	return nil
}

var awake struct {
	sync.Mutex
	release chan struct{}
}

func KeepAwake(on bool) {
	awake.Lock()
	defer awake.Unlock()
	if on == (awake.release != nil) {
		return
	}
	if !on {
		close(awake.release)
		awake.release = nil
		return
	}
	release := make(chan struct{})
	awake.release = release
	go func() {
		runtime.LockOSThread()
		_, _, _ = procSetExecutionState.Call(executionContinuous | executionSystem)
		<-release
		_, _, _ = procSetExecutionState.Call(executionContinuous)
		runtime.UnlockOSThread()
	}()
}

func DataDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Sismo")
	return dir, os.MkdirAll(dir, 0o700)
}

func ReportsDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Sismo")
	return dir, os.MkdirAll(dir, 0o755)
}

func explorer(arguments string) error {
	windir, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	command := exec.Command(filepath.Join(windir, "explorer.exe"))
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe ` + arguments}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

func OpenFile(path string) error { return explorer(`"` + path + `"`) }

func RevealFile(path string) error { return explorer(`/select,"` + path + `"`) }

func Inform(title, text string) { box(title, text, boxOK|boxInformation) }

func Confirm(owner uintptr, title, text string) bool {
	answer, _ := windows.MessageBox(windows.HWND(owner), windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr(title), boxYesNo|boxWarning)
	return answer == answerYes
}

func box(title, text string, style uint32) {
	_, _ = windows.MessageBox(0, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr(title), style)
}

func AcquireInstance() (func(), bool) {
	handle, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(mutexName))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(handle)
		return nil, false
	}
	return func() { _ = windows.CloseHandle(handle) }, true
}

func FocusWindow(class string) {
	name := windows.StringToUTF16Ptr(class)
	window, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(name)), 0)
	if window == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(window); iconic != 0 {
		_, _, _ = procShowWindow.Call(window, showRestore)
	}
	_, _, _ = procSetForegroundWindow.Call(window)
}
