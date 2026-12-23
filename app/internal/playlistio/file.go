package playlistio

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ReadFile 读取并解析一个导入文件。做了跨平台文件系统保护：
//   - 只接受普通文件（文件夹 / 设备等拒绝）；
//   - 大小超过 MaxFileBytes 拒绝，避免拖入超大文件卡死；
//   - 去掉 UTF-8 BOM（Windows 记事本保存的 JSON 常带）。
func ReadFile(path string) ([]Playlist, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取文件：%w", err)
	}
	if st.IsDir() {
		return nil, errors.New("这是一个文件夹，不是播放列表文件")
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("不是普通的文件")
	}
	if st.Size() > MaxFileBytes {
		return nil, fmt.Errorf("文件过大（超过 %d MB）", MaxFileBytes>>20)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取文件：%w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取文件失败：%w", err)
	}
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("文件过大（超过 %d MB）", MaxFileBytes>>20)
	}
	return Parse(data)
}

// ExportFileName 返回默认导出文件名。用本地时间 + 连字符，避免 Windows 上
// 冒号等非法文件名字符；用 .json 让用户可以跨平台直接查看 / 编辑。
func ExportFileName(now time.Time) string {
	return "bili-fm-playlists-" + now.Format("20060102-150405") + ".json"
}

// WriteDocument 把文档写入 dir，自动生成不与已有文件冲突的文件名（O_EXCL，
// 不覆盖用户已有导出文件）。成功返回实际写入的路径。
func WriteDocument(dir string, doc Document, now time.Time) (string, error) {
	data, err := MarshalDocument(doc)
	if err != nil {
		return "", fmt.Errorf("生成导出文件失败：%w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("无法创建下载目录：%w", err)
	}
	base := ExportFileName(now)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 0; n < 1000; n++ {
		name := base
		if n > 0 {
			name = fmt.Sprintf("%s-%d%s", stem, n+1, ext)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("无法写入导出文件：%w", err)
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(path)
			if werr == nil {
				werr = cerr
			}
			return "", fmt.Errorf("写入导出文件失败：%w", werr)
		}
		return path, nil
	}
	return "", errors.New("无法生成不重复的导出文件名")
}
