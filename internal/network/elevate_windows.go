package network

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	keepProcessHandle     = 0x00000040
	waitForLaunch         = 0x00000100
	suppressErrorDialogs  = 0x00000400
	hideWindow            = 0
	apartmentThreadedInit = windows.COINIT_APARTMENTTHREADED | windows.COINIT_DISABLE_OLE1DDE
)

type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	window     windows.Handle
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   windows.Handle
	itemList   uintptr
	class      *uint16
	classKey   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func startElevated(path, arguments string) (windows.Handle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, apartmentThreadedInit); err == nil || errors.Is(err, windows.Errno(windows.S_FALSE)) {
		defer windows.CoUninitialize()
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	parameters, err := windows.UTF16PtrFromString(arguments)
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{
		mask: keepProcessHandle | waitForLaunch | suppressErrorDialogs,
		verb: windows.StringToUTF16Ptr("runas"), file: file, parameters: parameters, show: hideWindow,
	}
	info.size = uint32(unsafe.Sizeof(info))
	launched, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	switch {
	case launched != 0 && info.process != 0:
		return info.process, nil
	case errors.Is(err, windows.ERROR_CANCELLED):
		return 0, errors.New("已取消系统授权")
	default:
		return 0, errors.New("无法启动网络组件，请检查系统授权或改用本地代理")
	}
}
