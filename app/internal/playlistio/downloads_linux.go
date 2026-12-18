//go:build linux

package playlistio

import (
	"os"
	"path/filepath"
	"strings"
)

// defaultDownloadsDir 先读 XDG_DOWNLOAD_DIR，再解析
// ~/.config/user-dirs.dirs 里的 `XDG_DOWNLOAD_DIR="$HOME/下载"`（桌面环境
// 本地化后目录名不一定是 Downloads），最后退回 ~/Downloads。
func defaultDownloadsDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("XDG_DOWNLOAD_DIR")); v != "" {
		return filepath.Clean(v), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cfg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	if data, err := os.ReadFile(filepath.Join(cfg, "user-dirs.dirs")); err == nil {
		if p := parseXDGDownloadDir(string(data), home); p != "" {
			return p, nil
		}
	}
	return filepath.Join(home, "Downloads"), nil
}

// parseXDGDownloadDir 解析 user-dirs.dirs：每行 KEY=VALUE，VALUE 通常是用
// 双引号包起来的 $HOME 路径，也支持 ${HOME} 与单引号。只认 XDG_DOWNLOAD_DIR。
func parseXDGDownloadDir(content, home string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "XDG_DOWNLOAD_DIR" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 {
			if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
				v = v[1 : len(v)-1]
			}
		}
		v = strings.ReplaceAll(v, "${HOME}", home)
		v = strings.ReplaceAll(v, "$HOME", home)
		if v == "" || !filepath.IsAbs(v) {
			return ""
		}
		return filepath.Clean(v)
	}
	return ""
}
