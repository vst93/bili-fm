//go:build linux

package playlistio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseXDGDownloadDir(t *testing.T) {
	home := "/home/u"
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"默认本地化目录", "# comment\nXDG_DOWNLOAD_DIR=\"$HOME/下载\"\n", "/home/u/下载"},
		{"大括号 HOME", "XDG_DOWNLOAD_DIR=\"${HOME}/Downloads\"", "/home/u/Downloads"},
		{"单引号", "XDG_DOWNLOAD_DIR='$HOME/dl'", "/home/u/dl"},
		{"非下载键忽略", "XDG_DESKTOP_DIR=\"$HOME/桌面\"\nXDG_DOWNLOAD_DIR=\"$HOME/下载\"", "/home/u/下载"},
		{"相对路径拒绝", "XDG_DOWNLOAD_DIR=\"Downloads\"", ""},
		{"没有键", "", ""},
	}
	for _, tc := range cases {
		if got := parseXDGDownloadDir(tc.in, home); got != tc.want {
			t.Errorf("%s：got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveDownloadsDirCreatesAndHonorsXDG(t *testing.T) {
	target := filepath.Join(t.TempDir(), "下载", "子目录")
	t.Setenv("XDG_DOWNLOAD_DIR", target)
	got, err := ResolveDownloadsDir()
	if err != nil {
		t.Fatalf("ResolveDownloadsDir: %v", err)
	}
	if got != target {
		t.Errorf("解析下载目录 = %q，want %q", got, target)
	}
	st, err := os.Stat(target)
	if err != nil || !st.IsDir() {
		t.Errorf("应该自动创建下载目录：%v", err)
	}
}

func TestDefaultDownloadsDirReadsUserDirs(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, ".config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "user-dirs.dirs"), []byte("XDG_DOWNLOAD_DIR=\"$HOME/我的下载\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DOWNLOAD_DIR", "")
	got, err := defaultDownloadsDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "我的下载")
	if got != want {
		t.Errorf("defaultDownloadsDir = %q，want %q", got, want)
	}
}
