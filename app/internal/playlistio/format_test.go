package playlistio

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMarshalParseRoundTrip(t *testing.T) {
	ps := []Playlist{
		{ID: "default", Name: "默认列表", Items: []Item{
			{ID: "BV1-11", Bvid: "BV1", Aid: 1, Cid: 11, Part: "P1", FirstFrame: "ff", Title: "标题 <1> & 测试", Pic: "pic"},
		}},
		{ID: "pl-2", Name: "通勤", Items: nil},
	}
	doc := NewDocument(ps, time.Date(2026, 12, 18, 21, 30, 0, 0, time.UTC))
	data, err := MarshalDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "标题 <1> & 测试") {
		t.Errorf("导出不应转义 HTML 字符：%s", data)
	}
	gotDoc := struct {
		App       string     `json:"app"`
		Version   int        `json:"version"`
		Exported  string     `json:"exportedAt"`
		Playlists []Playlist `json:"playlists"`
	}{}
	if err := json.Unmarshal(data, &gotDoc); err != nil {
		t.Fatal(err)
	}
	if gotDoc.App != AppName || gotDoc.Version != FormatVersion || gotDoc.Exported == "" {
		t.Errorf("文档头不对：%+v", gotDoc)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !reflect.DeepEqual(got, ps) {
		t.Errorf("round-trip 不一致：\n got %+v\nwant %+v", got, ps)
	}
}

func TestParseVariants(t *testing.T) {
	// UTF-8 BOM（Windows 记事本）。
	raw := []byte("\xEF\xBB\xBF" + `{"playlists":[{"name":"BOM","items":[]}]}`)
	if got, err := Parse(raw); err != nil || len(got) != 1 || got[0].Name != "BOM" {
		t.Fatalf("BOM 文件解析失败：%v %+v", err, got)
	}
	// 裸数组。
	if got, err := Parse([]byte(`[{"name":"A","items":[{"bvid":"BV1","cid":1}]}]`)); err != nil || len(got) != 1 || got[0].Name != "A" {
		t.Fatalf("裸列表数组解析失败：%v %+v", err, got)
	}
	// 单条播放列表对象。
	if got, err := Parse([]byte(`{"name":"单条","items":[]}`)); err != nil || len(got) != 1 || got[0].Name != "单条" {
		t.Fatalf("单条播放列表解析失败：%v %+v", err, got)
	}
	// 旧式条目数组。
	if got, err := Parse([]byte(`[{"bvid":"BV1","cid":11,"title":"旧条目"}]`)); err != nil || len(got) != 1 || len(got[0].Items) != 1 || got[0].Name != LegacyItemList {
		t.Fatalf("旧条目数组解析失败：%v %+v", err, got)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"空文件", "  \n", "为空"},
		{"非 JSON", "hello", "JSON"},
		{"坏 JSON", "{", "有效"},
		{"版本过新", `{"version":2,"playlists":[{"name":"A","items":[]}]}`, "版本过新"},
		{"空列表", `{"playlists":[]}`, "没有可导入"},
		{"缺少字段", `{"foo":1}`, "缺少 playlists"},
		{"字段类型错", `{"playlists":123}`, "数组"},
		{"无法识别数组", `[{"foo":1}]`, "无法识别"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.data))
			if err == nil {
				t.Fatal("应当报错")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误 %q 不含 %q", err.Error(), tc.want)
			}
		})
	}
}

func TestNormalizePlaylists(t *testing.T) {
	in := []Playlist{
		{Name: "  ", Items: []Item{
			{Bvid: "BV1", Cid: 11},
			{Bvid: "BV1", Cid: 11, Title: "重复"},
			{Bvid: ""}, // 空条目丢弃
		}},
		{Name: strings.Repeat("长", 50), Items: []Item{{Bvid: "BV2"}}},
	}
	got := NormalizePlaylists(in)
	if len(got) != 2 {
		t.Fatalf("列表数 = %d", len(got))
	}
	if got[0].Name != DefaultListName {
		t.Errorf("空名应补默认名，got %q", got[0].Name)
	}
	if len(got[0].Items) != 1 {
		t.Errorf("同 cid 条目应去重：%+v", got[0].Items)
	}
	if got[0].Items[0].ID != "BV1-11" {
		t.Errorf("空 ID 应补 bvid-cid：%q", got[0].Items[0].ID)
	}
	if n := len([]rune(got[1].Name)); n != MaxNameRunes {
		t.Errorf("超长名称应按 rune 截到 %d，实际 %d", MaxNameRunes, n)
	}
	if got[1].Items[0].ID != "BV2" {
		t.Errorf("无 cid 条目的 ID 应退回 bvid：%q", got[1].Items[0].ID)
	}
}
