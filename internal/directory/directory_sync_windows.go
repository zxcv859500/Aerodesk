//go:build windows

package directory

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

var moveFileExW = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func replaceFile(temp, destination string) (bool, error) {
	from, err := syscall.UTF16PtrFromString(temp)
	if err != nil {
		return false, err
	}
	to, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		return false, err
	}
	const moveFileReplaceExisting = 0x1
	const moveFileWriteThrough = 0x8
	result, _, callErr := moveFileExW.Call(
		uintptr(unsafe.Pointer(from)),
		uintptr(unsafe.Pointer(to)),
		moveFileReplaceExisting|moveFileWriteThrough,
	)
	if result == 0 {
		if callErr == syscall.Errno(0) {
			return false, errors.New("MoveFileExW failed without a system error")
		}
		return false, fmt.Errorf("replace directory state: %w", callErr)
	}
	return true, nil
}
