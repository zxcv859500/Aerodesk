package directory

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func loadSessionSigningKey(path string) (ed25519.PrivateKey, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			seed := make([]byte, ed25519.SeedSize)
			if _, err := rand.Read(seed); err != nil {
				return nil, err
			}
			file, err := createSessionSigningKeyFile(path)
			if errors.Is(err, os.ErrExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			createdInfo, err := file.Stat()
			if err != nil {
				_ = file.Close()
				_ = os.Remove(path)
				return nil, err
			}
			if err := validateSessionKeyPermissions(path, createdInfo); err != nil {
				_ = file.Close()
				_ = os.Remove(path)
				return nil, err
			}
			if _, err := file.Write(seed); err != nil {
				_ = file.Close()
				_ = os.Remove(path)
				return nil, err
			}
			if err := file.Sync(); err != nil {
				_ = file.Close()
				_ = os.Remove(path)
				return nil, err
			}
			if err := file.Close(); err != nil {
				_ = os.Remove(path)
				return nil, err
			}
			if err := syncSessionKeyDirectory(filepath.Dir(path)); err != nil {
				_ = os.Remove(path)
				return nil, err
			}
			return ed25519.NewKeyFromSeed(seed), nil
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() != ed25519.SeedSize {
			return nil, errors.New("session signing key is not a regular seed file")
		}
		if err := validateSessionKeyPermissions(path, info); err != nil {
			return nil, err
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		openedInfo, statErr := file.Stat()
		seed, readErr := io.ReadAll(io.LimitReader(file, ed25519.SeedSize+1))
		closeErr := file.Close()
		if statErr != nil || !os.SameFile(info, openedInfo) || readErr != nil || closeErr != nil || len(seed) != ed25519.SeedSize {
			return nil, errors.New("session signing key file changed or has invalid length")
		}
		return ed25519.NewKeyFromSeed(seed), nil
	}
	return nil, errors.New("could not initialize session signing key")
}
