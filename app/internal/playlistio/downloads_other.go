//go:build !windows && !darwin && !linux

package playlistio

import (
	"os"
	"path/filepath"
)

func defaultDownloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads"), nil
}
