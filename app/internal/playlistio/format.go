// Package playlistio 是播放列表导入导出的纯数据层：JSON 格式、文件读写、
// 默认下载目录解析。它不依赖 view / mygo，方便单测与跨平台编译。
package playlistio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	AppName       = "bili-fm"
	FormatVersion = 1
	// MaxFileBytes 是单个导入文件的读取上限（防止误拖超大文件把界面卡住）。
	MaxFileBytes = 10 << 20
)

// Item 是导出的播放列表条目（与 view.PlayItem 字段对应，但 JSON tag 稳定，
// 不随内部字段改名而破坏旧导出文件）。
type Item struct {
	ID         string `json:"id,omitempty"`
	Bvid       string `json:"bvid"`
	Aid        int64  `json:"aid,omitempty"`
	Cid        int64  `json:"cid,omitempty"`
	Part       string `json:"part,omitempty"`
	FirstFrame string `json:"firstFrame,omitempty"`
	Title      string `json:"title,omitempty"`
	Pic        string `json:"pic,omitempty"`
}

// Playlist 是导出文件里的一条播放列表。
type Playlist struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

// Document 是导出文件的顶层结构。
type Document struct {
	App        string     `json:"app"`
	Version    int        `json:"version"`
	ExportedAt string     `json:"exportedAt,omitempty"`
	Playlists  []Playlist `json:"playlists"`
}

// NewDocument 组装导出文档（时间戳用本地时间 RFC3339，便于用户辨认）。
func NewDocument(playlists []Playlist, now time.Time) Document {
	return Document{
		App:        AppName,
		Version:    FormatVersion,
		ExportedAt: now.Format(time.RFC3339),
		Playlists:  playlists,
	}
}

// MarshalDocument 把文档序列化成可读的缩进 JSON（保留中文与标题里的 <>&）。
func MarshalDocument(doc Document) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Parse 解析导入文件。接受：
//   - 标准导出文档：{ "app": ..., "version": 1, "playlists": [...] }
//   - 播放列表数组：[ { "name": ..., "items": [...] }, ... ]
//   - 单条播放列表对象：{ "name": ..., "items": [...] }
//   - 旧式条目数组：[ { "bvid": ..., "cid": ... }, ... ]（包成一条「导入的列表」）
//
// 会去掉 UTF-8 BOM（Windows 记事本常见），并在文件版本高于当前支持版本时拒绝。
func Parse(data []byte) ([]Playlist, error) {
	raw := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(raw) == 0 {
		return nil, errors.New("文件内容为空")
	}
	switch raw[0] {
	case '[':
		return parsePlaylistArray(raw)
	case '{':
		return parseObject(raw)
	default:
		return nil, errors.New("不是有效的播放列表文件（JSON 格式错误）")
	}
}

func parseObject(raw []byte) ([]Playlist, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
	}
	if plRaw, ok := obj["playlists"]; ok {
		if vRaw, ok := obj["version"]; ok {
			var v int
			if err := json.Unmarshal(vRaw, &v); err != nil {
				return nil, errors.New("不是有效的播放列表文件（version 字段错误）")
			}
			if v > FormatVersion {
				return nil, fmt.Errorf("文件版本过新（v%d），当前只支持 v%d", v, FormatVersion)
			}
		}
		return parsePlaylistArray(plRaw)
	}
	// 单条播放列表对象（没有 playlists 包装）。
	if _, hasName := obj["name"]; hasName {
		var pl Playlist
		if err := json.Unmarshal(raw, &pl); err != nil {
			return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
		}
		return []Playlist{pl}, nil
	}
	if _, hasItems := obj["items"]; hasItems {
		var pl Playlist
		if err := json.Unmarshal(raw, &pl); err != nil {
			return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
		}
		return []Playlist{pl}, nil
	}
	return nil, errors.New("不是有效的播放列表文件（缺少 playlists）")
}

func parsePlaylistArray(raw []byte) ([]Playlist, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, errors.New("文件里没有可导入的播放列表")
	}
	if raw[0] != '[' {
		return nil, errors.New("不是有效的播放列表文件（playlists 应为数组）")
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(raw, &elems); err != nil {
		return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
	}
	if len(elems) == 0 {
		return nil, errors.New("文件里没有可导入的播放列表")
	}
	// 看第一个元素的字段判断是列表数组还是旧式条目数组，避免 json.Unmarshal
	// 忽略未知字段后静默产出空列表。
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(elems[0], &probe); err != nil {
		return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
	}
	_, hasItems := probe["items"]
	_, hasName := probe["name"]
	if !hasItems && !hasName {
		_, hasBvid := probe["bvid"]
		_, hasCid := probe["cid"]
		if hasBvid || hasCid {
			var items []Item
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
			}
			return []Playlist{{Name: LegacyItemList, Items: items}}, nil
		}
		return nil, errors.New("不是有效的播放列表文件（无法识别列表字段）")
	}
	var lists []Playlist
	if err := json.Unmarshal(raw, &lists); err != nil {
		return nil, fmt.Errorf("不是有效的播放列表文件：%v", err)
	}
	if len(lists) == 0 {
		return nil, errors.New("文件里没有可导入的播放列表")
	}
	return lists, nil
}
