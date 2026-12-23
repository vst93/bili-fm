//go:build windows

package playlistio

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// defaultDownloadsDir 用 Windows 的 KnownFolder（FOLDERID_Downloads）：
// 它拿到的是用户实际设置的下载位置，可能已被重定向到 OneDrive 或其他盘，
// 不能简单拼 %USERPROFILE%\Downloads。
func defaultDownloadsDir() (string, error) {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT); err == nil && p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads"), nil
}
