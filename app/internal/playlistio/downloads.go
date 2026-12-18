package playlistio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveDownloadsDir 返回系统默认下载目录，并保证目录存在。各平台的
// defaultDownloadsDir 放在 downloads_<os>.go 里：Windows 用 KnownFolder
// （用户的下载目录可能被重定向到 OneDrive / 其他盘），Linux 读 XDG
// user-dirs.dirs（中文桌面环境通常把下载目录叫「下载」），macOS 用
// ~/Downloads。任何平台解析失败都退回 ~/Downloads。
func ResolveDownloadsDir() (string, error) {
	dir, err := defaultDownloadsDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			if err != nil {
				return "", fmt.Errorf("无法找到下载目录：%w", err)
			}
			return "", fmt.Errorf("无法找到用户主目录：%w", herr)
		}
		dir = filepath.Join(home, "Downloads")
	}
	dir = filepath.Clean(dir)
	if st, err := os.Stat(dir); err == nil {
		if !st.IsDir() {
			return "", fmt.Errorf("下载目录不是文件夹：%s", dir)
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("无法创建下载目录：%w", err)
		}
	} else {
		return "", fmt.Errorf("无法访问下载目录：%w", err)
	}
	return dir, nil
}
