//go:build windows

package directory

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func syncSessionKeyDirectory(string) error { return nil }

func createSessionSigningKeyFile(path string) (*os.File, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	descriptor, err := sessionKeySecurityDescriptor()
	if err != nil {
		return nil, err
	}
	attributes := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: descriptor,
	}
	handle, err := windows.CreateFile(
		pathPointer,
		windows.GENERIC_WRITE,
		0,
		&attributes,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if err == windows.ERROR_FILE_EXISTS || err == windows.ERROR_ALREADY_EXISTS {
			return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrExist}
		}
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(handle), path)
	if file == nil {
		_ = windows.CloseHandle(handle)
		return nil, errors.New("could not wrap session signing key file handle")
	}
	return file, nil
}

func validateSessionKeyPermissions(path string, _ os.FileInfo) error {
	currentUser, err := currentSessionKeyUserSID()
	if err != nil {
		return err
	}
	security, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return err
	}
	owner, _, err := security.Owner()
	if err != nil || owner == nil || !owner.Equals(currentUser) {
		return errors.New("session signing key must be owned by the current Windows account")
	}
	wanted, err := sessionKeySecurityDescriptor()
	if err != nil {
		return err
	}
	actualText := security.String()
	actualDACL := strings.Index(actualText, "D:")
	wantedText := wanted.String()
	wantedDACL := strings.Index(wantedText, "D:")
	if actualDACL < 0 || wantedDACL < 0 || actualText[actualDACL:] != wantedText[wantedDACL:] {
		return errors.New("session signing key ACL must grant access only to the current Windows account")
	}
	return nil
}

func currentSessionKeyUserSID() (*windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	if user == nil || user.User.Sid == nil {
		return nil, errors.New("could not identify the current Windows account")
	}
	return user.User.Sid, nil
}

func sessionKeySecurityDescriptor() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := currentSessionKeyUserSID()
	if err != nil {
		return nil, err
	}
	userSID := user.String()
	return windows.SecurityDescriptorFromString("O:" + userSID + "D:P(A;;FA;;;" + userSID + ")")
}
