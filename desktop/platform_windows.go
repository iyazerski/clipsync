package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const startupTaskID = "ClipsyncStartupTask"

// WinRT interface IDs and enum values from the Windows SDK.
var (
	iidIAsyncInfo         = windows.GUID{Data1: 0x00000036, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIStartupTaskStatic = windows.GUID{Data1: 0xee5b60bd, Data2: 0xa148, Data3: 0x41a7, Data4: [8]byte{0xb2, 0x6e, 0xe8, 0xb8, 0x8a, 0x1e, 0x62, 0xf8}}
	iidIAppInstanceStatic = windows.GUID{Data1: 0x9d11e77f, Data2: 0x9ea6, Data3: 0x47af, Data4: [8]byte{0xa6, 0xec, 0x46, 0x78, 0x4c, 0x5b, 0xa2, 0x54}}
)

const (
	roInitMultithreaded = 1
	rpcEChangedMode     = 0x80010106

	asyncStarted   = 0
	asyncCompleted = 1

	startupStateDisabled        = 0
	startupStateDisabledByUser  = 1
	startupStateEnabled         = 2
	startupStateDisabledPolicy  = 3
	startupStateEnabledByPolicy = 4

	activationStartupTask = 1020
)

var (
	combase              = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize     = combase.NewProc("RoInitialize")
	procRoUninitialize   = combase.NewProc("RoUninitialize")
	procRoGetFactory     = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateStr = combase.NewProc("WindowsCreateString")
	procWindowsDeleteStr = combase.NewProc("WindowsDeleteString")
)

type comObj struct {
	vtable *[16]uintptr
}

func (o *comObj) release() {
	if o != nil {
		syscall.SyscallN(o.vtable[2], uintptr(unsafe.Pointer(o)))
	}
}

func (o *comObj) queryInterface(iid *windows.GUID) (*comObj, error) {
	var out *comObj
	hr, _, _ := syscall.SyscallN(o.vtable[0], uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil, hresultErr("QueryInterface", hr)
	}
	return out, nil
}

func hresultErr(op string, hr uintptr) error {
	return fmt.Errorf("%s failed: 0x%08x", op, uint32(hr))
}

func newHString(s string) (uintptr, error) {
	units := utf16.Encode([]rune(s))
	var ptr *uint16
	if len(units) > 0 {
		ptr = &units[0]
	}
	var h uintptr
	hr, _, _ := procWindowsCreateStr.Call(uintptr(unsafe.Pointer(ptr)), uintptr(len(units)), uintptr(unsafe.Pointer(&h)))
	if int32(hr) < 0 {
		return 0, hresultErr("WindowsCreateString", hr)
	}
	return h, nil
}

func deleteHString(h uintptr) {
	if h != 0 {
		procWindowsDeleteStr.Call(h)
	}
}

func runWinRT(fn func() error) error {
	done := make(chan error, 1)
	go func() {
		// Keep WinRT initialization off MyGo's UI thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		hr, _, _ := procRoInitialize.Call(roInitMultithreaded)
		if uint32(hr) != rpcEChangedMode {
			if int32(hr) < 0 {
				done <- hresultErr("RoInitialize", hr)
				return
			}
			defer procRoUninitialize.Call()
		}
		done <- fn()
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return errors.New("timed out waiting for Windows startup task API")
	}
}

func getActivationFactory(className string, iid *windows.GUID) (*comObj, error) {
	h, err := newHString(className)
	if err != nil {
		return nil, err
	}
	defer deleteHString(h)
	var factory *comObj
	hr, _, _ := procRoGetFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 {
		return nil, hresultErr("RoGetActivationFactory("+className+")", hr)
	}
	return factory, nil
}

// awaitAsyncOp waits for op and stores its result in out, which must match the
// operation's result type.
func awaitAsyncOp(op *comObj, out unsafe.Pointer) error {
	info, err := op.queryInterface(&iidIAsyncInfo)
	if err != nil {
		return err
	}
	defer info.release()
	defer syscall.SyscallN(info.vtable[10], uintptr(unsafe.Pointer(info))) // IAsyncInfo::Close

	deadline := time.Now().Add(2 * time.Second)
	for {
		var status int32
		hr, _, _ := syscall.SyscallN(info.vtable[7], uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(&status))) // get_Status
		if int32(hr) < 0 {
			return hresultErr("IAsyncInfo.Status", hr)
		}
		if status != asyncStarted {
			if status == asyncCompleted {
				// Results can't be read once the deferred Close has run.
				hr, _, _ = syscall.SyscallN(op.vtable[8], uintptr(unsafe.Pointer(op)), uintptr(out)) // GetResults
				if int32(hr) < 0 {
					return hresultErr("IAsyncOperation.GetResults", hr)
				}
				return nil
			}
			var code uint32
			syscall.SyscallN(info.vtable[8], uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(&code))) // get_ErrorCode
			return fmt.Errorf("async operation ended with status %d (0x%08x)", status, code)
		}
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for async operation")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func withStartupTask(fn func(task *comObj) error) error {
	return runWinRT(func() error {
		statics, err := getActivationFactory("Windows.ApplicationModel.StartupTask", &iidIStartupTaskStatic)
		if err != nil {
			return err
		}
		defer statics.release()

		id, err := newHString(startupTaskID)
		if err != nil {
			return err
		}
		defer deleteHString(id)

		var op *comObj
		hr, _, _ := syscall.SyscallN(statics.vtable[7], uintptr(unsafe.Pointer(statics)), id, uintptr(unsafe.Pointer(&op))) // GetAsync
		if int32(hr) < 0 {
			return hresultErr("StartupTask.GetAsync", hr)
		}
		defer op.release()
		var task *comObj
		if err := awaitAsyncOp(op, unsafe.Pointer(&task)); err != nil {
			return err
		}
		defer task.release()
		return fn(task)
	})
}

func startupTaskState(task *comObj) (int32, error) {
	var state int32
	hr, _, _ := syscall.SyscallN(task.vtable[8], uintptr(unsafe.Pointer(task)), uintptr(unsafe.Pointer(&state))) // get_State
	if int32(hr) < 0 {
		return 0, hresultErr("StartupTask.State", hr)
	}
	return state, nil
}

func openAtLogin() bool {
	var enabled bool
	err := withStartupTask(func(task *comObj) error {
		state, err := startupTaskState(task)
		if err != nil {
			return err
		}
		enabled = state == startupStateEnabled || state == startupStateEnabledByPolicy
		return nil
	})
	if err != nil {
		log.Printf("reading startup task: %v", err)
		return false
	}
	return enabled
}

func setOpenAtLogin(on bool) error {
	return withStartupTask(func(task *comObj) error {
		if !on {
			hr, _, _ := syscall.SyscallN(task.vtable[7], uintptr(unsafe.Pointer(task))) // Disable
			if int32(hr) < 0 {
				return hresultErr("StartupTask.Disable", hr)
			}
			return nil
		}
		var op *comObj
		hr, _, _ := syscall.SyscallN(task.vtable[6], uintptr(unsafe.Pointer(task)), uintptr(unsafe.Pointer(&op))) // RequestEnableAsync
		if int32(hr) < 0 {
			return hresultErr("StartupTask.RequestEnableAsync", hr)
		}
		defer op.release()
		var state int32
		if err := awaitAsyncOp(op, unsafe.Pointer(&state)); err != nil {
			return err
		}
		switch state {
		case startupStateEnabled, startupStateEnabledByPolicy:
			return nil
		case startupStateDisabledByUser:
			return errors.New("startup task is disabled in Windows Settings")
		case startupStateDisabledPolicy:
			return errors.New("startup task is disabled by policy")
		case startupStateDisabled:
			return errors.New("startup task was not enabled")
		default:
			return fmt.Errorf("unexpected startup task state %d", state)
		}
	})
}

func wasOpenedAtLogin() bool {
	var atLogin bool
	err := runWinRT(func() error {
		statics, err := getActivationFactory("Windows.ApplicationModel.AppInstance", &iidIAppInstanceStatic)
		if err != nil {
			return err
		}
		defer statics.release()

		var args *comObj
		hr, _, _ := syscall.SyscallN(statics.vtable[7], uintptr(unsafe.Pointer(statics)), uintptr(unsafe.Pointer(&args))) // GetActivatedEventArgs
		if int32(hr) < 0 || args == nil {
			return nil
		}
		defer args.release()

		var kind int32
		hr, _, _ = syscall.SyscallN(args.vtable[6], uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&kind))) // IActivatedEventArgs.Kind
		if int32(hr) >= 0 && kind == activationStartupTask {
			atLogin = true
		}
		return nil
	})
	if err != nil {
		log.Printf("checking activation args: %v", err)
	}
	return atLogin
}

func computerName() string {
	name, _ := os.Hostname()
	return name
}
