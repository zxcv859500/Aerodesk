//go:build !windows

package directory

import (
	"fmt"
	"os"
	"path/filepath"
)

func replaceFile(temp, destination string) (bool, error) {
	if err := os.Rename(temp, destination); err != nil {
		return false, err
	}
	dir, err := os.Open(filepath.Dir(destination))
	if err != nil {
		return true, fmt.Errorf("open directory after state replacement: %w", err)
	}
	if err := dir.Sync(); err != nil {
		dir.Close()
		return true, fmt.Errorf("sync directory after state replacement: %w", err)
	}
	if err := dir.Close(); err != nil {
		return true, fmt.Errorf("close directory after state replacement: %w", err)
	}
	return true, nil
}
