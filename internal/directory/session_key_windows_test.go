//go:build windows

package directory

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSessionSigningKeyRejectsBroadWindowsACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory.session-key")
	if _, err := loadSessionSigningKey(path); err != nil {
		t.Fatal(err)
	}

	broad, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := broad.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSessionKeyPermissions(path, info); err == nil {
		t.Fatal("broadly readable session signing key ACL was accepted")
	}
}
