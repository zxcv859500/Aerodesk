//go:build !windows

package devicelist

import (
	"os"
	"path/filepath"
)

func replaceFile(temp, destination string) error {
	return os.Rename(temp, destination)
}

func syncDirectory(path string) error {
	directory, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	if err := directory.Sync(); err != nil {
		_ = directory.Close()
		return err
	}
	return directory.Close()
}
