//go:build windows

package clientidentity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"runtime"

	"github.com/danieljoos/wincred"
	"golang.org/x/sys/windows"
)

func (s *Store) LoadOrCreate() (*Identity, error) {
	var identity *Identity
	err := s.withStoreLock(func() error {
		existing, err := s.read()
		if err != nil {
			return err
		}
		if existing != nil {
			identity = existing
			return nil
		}

		seed := make([]byte, ed25519.SeedSize)
		if _, err := rand.Read(seed); err != nil {
			return fmt.Errorf("generate Windows client identity: %w", err)
		}
		defer clear(seed)

		identity, err = identityFromSeed(seed)
		if err != nil {
			return err
		}

		credential := wincred.NewGenericCredential(s.targetName())
		credential.UserName = s.account
		credential.CredentialBlob = append([]byte(nil), seed...)
		defer clear(credential.CredentialBlob)
		if err := credential.Write(); err != nil {
			identity = nil
			return fmt.Errorf("write Windows Credential Manager client identity: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return identity, nil
}

func (s *Store) Load() (*Identity, error) {
	var identity *Identity
	err := s.withStoreLock(func() error {
		var err error
		identity, err = s.read()
		return err
	})
	if err != nil {
		return nil, err
	}
	return identity, nil
}

func (s *Store) Delete() error {
	return s.withStoreLock(func() error {
		credential, err := wincred.GetGenericCredential(s.targetName())
		if errors.Is(err, wincred.ErrElementNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read Windows Credential Manager client identity for deletion: %w", err)
		}
		if err := credential.Delete(); err != nil && !errors.Is(err, wincred.ErrElementNotFound) {
			return fmt.Errorf("delete Windows Credential Manager client identity: %w", err)
		}
		return nil
	})
}

func (s *Store) read() (*Identity, error) {
	credential, err := wincred.GetGenericCredential(s.targetName())
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Windows Credential Manager client identity: %w", err)
	}
	defer clear(credential.CredentialBlob)

	if len(credential.CredentialBlob) != ed25519.SeedSize {
		return nil, ErrInvalidSeed
	}
	identity, err := identityFromSeed(credential.CredentialBlob)
	if err != nil {
		return nil, fmt.Errorf("invalid Windows Credential Manager client identity: %w", err)
	}
	return identity, nil
}

func (s *Store) withStoreLock(operation func() error) (resultErr error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("get current Windows user for client identity lock: %w", err)
	}
	key := sha256.Sum256([]byte(s.service + "\x00" + s.account))
	name := fmt.Sprintf(`Global\AeroDesk.ClientIdentity.%s.%x`, user.User.Sid.String(), key[:])
	nameUTF16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return fmt.Errorf("prepare Windows client identity lock: %w", err)
	}

	// Windows mutex ownership is tied to an OS thread, so keep the lock and release
	// on the same thread even if the goroutine would otherwise migrate.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	mutex, err := windows.CreateMutex(nil, false, nameUTF16)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if mutex != 0 {
			_ = windows.CloseHandle(mutex)
		}
		return fmt.Errorf("create Windows client identity lock: %w", err)
	}
	if mutex == 0 {
		return fmt.Errorf("create Windows client identity lock: %w", err)
	}
	defer windows.CloseHandle(mutex)

	waitResult, err := windows.WaitForSingleObject(mutex, windows.INFINITE)
	if err != nil {
		return fmt.Errorf("wait for Windows client identity lock: %w", err)
	}
	if waitResult != windows.WAIT_OBJECT_0 && waitResult != windows.WAIT_ABANDONED {
		return fmt.Errorf("wait for Windows client identity lock returned status 0x%x", waitResult)
	}
	defer func() {
		if err := windows.ReleaseMutex(mutex); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("release Windows client identity lock: %w", err))
		}
	}()
	return operation()
}
