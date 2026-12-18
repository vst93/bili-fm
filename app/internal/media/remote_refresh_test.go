package media

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// expiringRangeServer 模拟 B 站 CDN：/old 探测时给总长度，之后后续 Range
// 全部返回 403（签名过期）；/new 正常提供同一份数据。返回的 *Server 与数据。
func expiringRangeServer(t *testing.T, size int) (*httptest.Server, []byte) {
	t.Helper()
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i*11 + 3)
	}
	var probeSeen atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			if r.Header.Get("Range") == "bytes=0-0" && probeSeen.CompareAndSwap(false, true) {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(data)))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(data[:1])
				return
			}
			w.WriteHeader(http.StatusForbidden)
		case "/new":
			start, end := 0, len(data)-1
			if rng := r.Header.Get("Range"); rng != "" {
				if _, err := fmt.Sscanf(rng, "bytes=%d-%d", &start, &end); err != nil {
					start, end = 0, len(data)-1
				}
			}
			if start > end || start >= len(data) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			end = min(end, len(data)-1)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(data[start : end+1])
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, data
}

// TestRemoteFileRefreshesExpiredURL 钉住「暂停/挂起后旧签名 URL 取后续块
// 403」时的原地恢复：刷新回调拿新 URL，同一块立即重试，读到的字节不变。
func TestRemoteFileRefreshesExpiredURL(t *testing.T) {
	srv, data := expiringRangeServer(t, remoteChunk*3)
	f, err := newRemoteFile(srv.URL+"/old", nil)
	if err != nil {
		t.Fatalf("探测阶段不应失败：%v", err)
	}
	defer f.Close()
	var refreshCalls atomic.Int64
	f.setRefresh(func() (string, error) {
		refreshCalls.Add(1)
		return srv.URL + "/new", nil
	})

	buf := make([]byte, 32)
	if _, err := io.ReadFull(f, buf); err != nil {
		t.Fatalf("旧 URL 403 后应刷新并读到数据：%v", err)
	}
	for i := range buf {
		if buf[i] != data[i] {
			t.Fatalf("刷新后第 %d 字节 = %d，want %d", i, buf[i], data[i])
		}
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("刷新回调调用 %d 次，想 1", got)
	}
	// 已经换到新 URL：跳到后一块再读不应再次刷新。
	if _, err := f.Seek(int64(remoteChunk*2), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 16)
	if _, err := io.ReadFull(f, got); err != nil {
		t.Fatalf("换 URL 后读后续块失败：%v", err)
	}
	for i := range got {
		if want := data[remoteChunk*2+i]; got[i] != want {
			t.Fatalf("后续块第 %d 字节 = %d，want %d", i, got[i], want)
		}
	}
	if n := refreshCalls.Load(); n != 1 {
		t.Fatalf("换地址后读后续块又刷新了 %d 次，想仍为 1", n)
	}
}

// TestRemoteFileRefreshRetriesAfterRefreshError 钉住刷新接口本身短时失败
// （例如系统刚唤醒网络未就绪）时：fetchChunk 的普通重试窗口内会再次调用
// 刷新回调并恢复，不会因为刷新失败就永久报错。
func TestRemoteFileRefreshRetriesAfterRefreshError(t *testing.T) {
	srv, data := expiringRangeServer(t, remoteChunk*2)
	f, err := newRemoteFile(srv.URL+"/old", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var refreshCalls atomic.Int64
	f.setRefresh(func() (string, error) {
		n := refreshCalls.Add(1)
		if n == 1 {
			return "", fmt.Errorf("network not ready")
		}
		return srv.URL + "/new", nil
	})
	buf := make([]byte, 16)
	if _, err := io.ReadFull(f, buf); err != nil {
		t.Fatalf("刷新重试后应能读到数据：%v", err)
	}
	if !equalBytes(buf, data[:16]) {
		t.Fatal("刷新重试后数据不一致")
	}
	if got := refreshCalls.Load(); got != 2 {
		t.Fatalf("刷新回调调用 %d 次，想 2（第一次失败后重试）", got)
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestExpiredStatusClassification(t *testing.T) {
	for _, code := range []int{401, 403, 404, 410} {
		if !isExpiredStatus(code) {
			t.Errorf("%d 应识别为签名过期/资源失效状态", code)
		}
	}
	for _, code := range []int{200, 206, 400, 408, 429, 500} {
		if isExpiredStatus(code) {
			t.Errorf("%d 不应被当作地址过期", code)
		}
	}
}
