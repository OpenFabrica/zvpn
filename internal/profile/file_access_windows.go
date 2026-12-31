package profile

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openLocked(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errNotWritable
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	switch {
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION):
		return nil, errInUse
	case err != nil:
		return nil, errNotWritable
	}
	return os.NewFile(uintptr(handle), path), nil
}

type fileRenameInfo struct {
	flags      uint32
	directory  windows.Handle
	nameLength uint32
	name       [windows.MAX_LONG_PATH]uint16
}

func replaceFile(replacement, path string) error {
	source, err := windows.UTF16PtrFromString(replacement)
	if err != nil {
		return err
	}
	target, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	info := fileRenameInfo{flags: windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS}
	if len(target) > len(info.name) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	copy(info.name[:], target)
	info.nameLength = uint32(2 * (len(target) - 1))
	handle, err := windows.CreateFile(source, windows.DELETE|windows.SYNCHRONIZE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	return windows.SetFileInformationByHandle(handle, windows.FileRenameInfoEx, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
}

func matchPermissions(replacement *os.File, path string, mode os.FileMode) error {
	if err := replacement.Chmod(mode); err != nil {
		return err
	}
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil
	}
	if err != nil {
		return err
	}
	control, _, err := descriptor.Control()
	if err != nil {
		return err
	}
	accessRules, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	inheritance := windows.SECURITY_INFORMATION(windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		inheritance = windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	return windows.SetNamedSecurityInfo(replacement.Name(), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|inheritance, nil, nil, accessRules, nil)
}
