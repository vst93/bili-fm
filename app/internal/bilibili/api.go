package bilibili

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var LoginStatus = false
var SESSDATA_KEY = "SESSDATA"

// ErrNotLoggedIn 表示「账号未登录 / 登录已过期」：B 站的接口都用 code -101 表示
// 这件事（cookie 缺失、SESSDATA 过期、被踢下线都一样）。app 层靠它把本地登录态
// 收起来并提示重新扫码，而不是弹一句笼统的「加载失败」。
//
// 用户 2026-11-11 报「动态列表加载报错，登录了也还是报错」：根因就是 SESSDATA
// 早就过期，而本地只看 KV 里的 uname 就认为「已登录」，于是每个列表都去请求、
// 每个都拿 -101。
var ErrNotLoggedIn = errors.New("登录已过期，请重新登录")

// apiError 把接口返回的非 0 code 翻成一个错误：
//
//	-101（账号未登录）        → ErrNotLoggedIn（调用方据此清登录态）
//	其它 code                 → 带上 code 与上游文案（B 站的 message 基本是中文，
//	                            failReason 会原样透给用户）
//
// 此前这些位置一律 errors.New("API returned non-zero code")：既丢掉了 -101 这个
// 关键信号，用户看到的也只是「请稍后重试」。
func apiError(code int, message string) error {
	if code == -101 {
		return ErrNotLoggedIn
	}
	message = strings.TrimSpace(message)
	if message != "" {
		return fmt.Errorf("接口返回 %d：%s", code, message)
	}
	return fmt.Errorf("接口返回 %d", code)
}

var Ticket = ""
var QrCocdeKey = ""

type BL struct {
}

// 共享 HTTP 客户端：带 IPv4 强制 + 连接池，用于 FetchImage
var fetchImageClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:          50,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ForceAttemptHTTP2:     false,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp4", addr)
			}
			ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
			if err != nil {
				ips, _ = net.DefaultResolver.LookupIP(ctx, "ip", host)
			}
			if len(ips) > 0 {
				return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort(ips[0].String(), port))
			}
			return nil, fmt.Errorf("no addresses for %s", host)
		},
	},
}

func NewBL() *BL {
	return &BL{}
}

func (bl *BL) HmacSha256(key string, data string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

func Timestamp2Date(timestamp int64) string {
	date := time.Unix(timestamp, 0)
	year := date.Year()
	month := fmt.Sprintf("%02d", date.Month())
	day := fmt.Sprintf("%02d", date.Day())
	hour := fmt.Sprintf("%02d", date.Hour())
	minute := fmt.Sprintf("%02d", date.Minute())
	second := fmt.Sprintf("%02d", date.Second())
	return fmt.Sprintf("%d-%s-%s %s:%s:%s", year, month, day, hour, minute, second)
}

func (bl *BL) GetLoginStatus() bool {
	return LoginStatus
}

func (bl *BL) SetLoginStatus(status bool) {
	LoginStatus = status
}

func (bl *BL) GetSESSDATA() string {
	val := GetItem(SESSDATA_KEY)
	if val == nil {
		return ""
	}
	return string(GetItem(SESSDATA_KEY).(string))
}

func (bl *BL) SetSESSDATA(data string) {
	SetItem(SESSDATA_KEY, data)
}

type QRCodeResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		QRCodeKey string `json:"qrcode_key"`
		URL       string `json:"url"`
	} `json:"data"`
}

func (bl *BL) GetLoginQRCode() (string, error) {
	fmt.Println("获取登录二维码")
	client := &http.Client{}
	req, err := http.NewRequest("GET", "https://passport.bilibili.com/x/passport-login/web/qrcode/generate", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var qrcodeResp QRCodeResponse
	err = json.Unmarshal(body, &qrcodeResp)
	if err != nil {
		return "", err
	}

	if qrcodeResp.Code == 0 {
		QrCocdeKey = qrcodeResp.Data.QRCodeKey
		return qrcodeResp.Data.URL, nil
	}

	return "", fmt.Errorf("failed to get QR code: %s", qrcodeResp.Message)
}

func (bl *BL) GetBiliTicket(csrf string) (string, error) {
	if Ticket != "" {
		return Ticket, nil
	}

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	hexSign := bl.HmacSha256("XgwSnGZ1p", "ts"+ts)

	params := url.Values{}
	params.Add("key_id", "ec02")
	params.Add("hexsign", hexSign)
	params.Add("context[ts]", ts)
	params.Add("csrf", csrf)

	url := "https://api.bilibili.com/bapis/bilibili.api.ticket.v1.Ticket/GenWebTicket"
	req, err := http.NewRequest("POST", url+"?"+params.Encode(), nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:109.0) Gecko/20100101 Firefox/115.0")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP error! status: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var data struct {
		Code int `json:"code"`
		Data struct {
			Ticket string `json:"ticket"`
		} `json:"data"`
	}
	err = json.Unmarshal(body, &data)
	if err != nil {
		return "", err
	}

	if data.Code != 0 {
		return "", fmt.Errorf("API error! code: %d", data.Code)
	}

	Ticket = data.Data.Ticket
	return Ticket, nil
}

type SearchResult struct {
	PictureURL string `json:"picture_url"`
	URL        string `json:"url"`
	Title      string `json:"title"`
	Views      string `json:"views"`
	DanmuCount int    `json:"danmuCount"`
	Author     string `json:"author"`
	Date       string `json:"date"`
	// Length 是时长文本（B 站搜索直接返回 "mm:ss"），列表卡片用作封面角标。
	Length string `json:"length"`
	// Bvid / Aid 供后续取分集与播放地址用。
	Bvid string `json:"bvid"`
	Aid  int64  `json:"aid"`
}

// searchPageSize 是搜索接口单页条数。B 站对 page_size 的上限是 50；
// 保留原实现的值，避免改变首屏数量与接口行为。
const searchPageSize = 50

// SearchVideoPage 拉搜索结果的第 page 页（从 1 起），并返回是否还有下一页。
//
// 原版 Tauri 前端只拉第 1 页（searchList 没有无限滚动），原生版要补上
// 「滚到底继续加载」，所以把页码作为参数透传给同一个接口。接口在 data 里
// 返回 numPages（总页数），优先用它判断；老响应没有这个字段时，退回
// 「非空页就再试一页」。服务端可能缩小页大小，不能要求必须满 50 条；
// 空页或重复页由调用方停止续页。
func (bl *BL) SearchVideoPage(keyword, order string, page int) ([]SearchResult, bool, error) {
	if page < 1 {
		page = 1
	}
	var orderType string
	switch order {
	case "click":
		orderType = "click"
	case "update":
		orderType = "pubdate"
	default:
		orderType = "totalrank"
	}

	ticket, err := bl.GetBiliTicket("")
	if err != nil {
		return nil, false, err
	}

	encodedKeyword := url.QueryEscape(keyword)
	apiURL := fmt.Sprintf("https://api.bilibili.com/x/web-interface/wbi/search/type?search_type=video&page=%d&page_size=%d&order=%s&keyword=%s",
		page, searchPageSize, orderType, encodedKeyword)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, false, err
	}

	req.Header.Set("authority", "api.bilibili.com")
	req.Header.Set("accept", "*/*")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9")
	req.Header.Set("origin", "https://search.bilibili.com")
	req.Header.Set("referer", "https://search.bilibili.com/video")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Safari/537.36 Edg/116.0.1938.62")
	req.Header.Set("Cookie", "bili_ticket="+ticket)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("搜索接口返回 %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, false, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Result []struct {
				Pic   string `json:"pic"`
				Bvid  string `json:"bvid"`
				Aid   int64  `json:"aid"`
				Title string `json:"title"`
				// B 站现在把时长放在 duration（"mm:ss"）；length 是旧字段，
				// 有些返回里已不存在（Tauri 版只读 length，角标因此是空的）。
				Duration    string `json:"duration"`
				Length      string `json:"length"`
				Play        int    `json:"play"`
				VideoReview int    `json:"video_review"`
				Author      string `json:"author"`
				Pubdate     int64  `json:"pubdate"`
			} `json:"result"`
			NumPages   int `json:"numPages"`
			NumResults int `json:"numResults"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return nil, false, err
	}
	if apiResponse.Code != 0 {
		return nil, false, fmt.Errorf("搜索接口返回 code=%d", apiResponse.Code)
	}

	var results []SearchResult
	for _, item := range apiResponse.Data.Result {
		title := item.Title
		// title = title.replace("<em class=\"keyword\">", "").replace("</em>", "")
		title = strings.ReplaceAll(title, "<em class=\"keyword\">", "")
		title = strings.ReplaceAll(title, "</em>", "")
		// 搜索标题里带 HTML 实体（&amp; 等），解一次更干净（Rust 版同样处理）。
		title = html.UnescapeString(title)
		views := strconv.Itoa(item.Play)
		if item.Play > 1000000 {
			views = fmt.Sprintf("%.1f万", float64(item.Play)/10000)
		}
		date := time.Unix(item.Pubdate, 0).Format("2006-01-02")

		results = append(results, SearchResult{
			PictureURL: absoluteURL(item.Pic),
			URL:        fmt.Sprintf("https://www.bilibili.com/video/%s", item.Bvid),
			Title:      title,
			Views:      views,
			DanmuCount: item.VideoReview,
			Author:     item.Author,
			Date:       date,
			Length:     firstNonEmpty(item.Duration, item.Length),
			Bvid:       item.Bvid,
			Aid:        item.Aid,
		})
	}

	hasMore := false
	if apiResponse.Data.NumPages > 0 {
		hasMore = page < apiResponse.Data.NumPages
	} else if len(results) > 0 {
		hasMore = true
	}
	return results, hasMore, nil
}

// SearchVideo 保留旧调用点的单页接口（第 1 页），失败时返回空结果。
func (bl *BL) SearchVideo(keyword, order string) (res []SearchResult) {
	res, _, _ = bl.SearchVideoPage(keyword, order, 1)
	return res
}

// ----------- begin - getCList -----------
type VideoInfo struct {
	Bvid      string    `json:"bvid"`
	Aid       int       `json:"aid"`
	Title     string    `json:"title"`
	Desc      string    `json:"desc"`
	Videos    int       `json:"videos"`
	Pic       string    `json:"pic"`
	OwnerMid  int       `json:"owner_mid"`
	OwnerName string    `json:"owner_name"`
	OwnerFace string    `json:"owner_face"`
	Pages     []Page    `json:"pages"`
	Cid       int       `json:"cid"`
	Stat      VideoStat `json:"stat"`
	// Staff 是合作视频的参与 UP 主（单 UP 视频为空）。
	Staff []StaffMember `json:"staff"`
}

// StaffMember 是合作视频的一位参与 UP 主。
type StaffMember struct {
	Mid   int    `json:"mid"`
	Name  string `json:"name"`
	Title string `json:"title"`
	Face  string `json:"face"`
}

// VideoStat 是视频的互动数，主区操作行下面显示（对应原版的 stat）。
type VideoStat struct {
	Like     int64 `json:"like"`
	Coin     int64 `json:"coin"`
	Favorite int64 `json:"favorite"`
	View     int64 `json:"view"`
}

type Page struct {
	Cid       int    `json:"cid"`
	Page      int    `json:"page"`
	From      string `json:"from"`
	Part      string `json:"part"`
	Duration  int    `json:"duration"`
	Vid       string `json:"vid"`
	Weblink   string `json:"weblink"`
	Dimension struct {
		Width  int `json:"width"`
		Height int `json:"height"`
		Rotate int `json:"rotate"`
	} `json:"dimension"`
	FirstFrame string `json:"first_frame"`
}

func (bl *BL) GetCList(bvid string) (videoInfo VideoInfo) {
	if bvid == "" {
		return
	}
	url := "https://api.bilibili.com/x/web-interface/view?bvid=" + bvid

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Println("Error fetching data:", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("Error reading response body:", err)
		return
	}

	var result struct {
		Code int `json:"code"`
		Data struct {
			Bvid   string `json:"bvid"`
			Aid    int    `json:"aid"`
			Title  string `json:"title"`
			Desc   string `json:"desc"`
			Videos int    `json:"videos"`
			Pic    string `json:"pic"`
			Owner  struct {
				Mid  int    `json:"mid"`
				Name string `json:"name"`
				Face string `json:"face"`
			} `json:"owner"`
			Pages []Page `json:"pages"`
			// Staff 是合作视频的参与 UP 主（含主 UP）；单 UP 视频为空。
			Staff []struct {
				Mid   int    `json:"mid"`
				Name  string `json:"name"`
				Title string `json:"title"`
				Face  string `json:"face"`
			} `json:"staff"`
			Stat struct {
				Like     int64 `json:"like"`
				Coin     int64 `json:"coin"`
				Favorite int64 `json:"favorite"`
				View     int64 `json:"view"`
			} `json:"stat"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &result)
	if err != nil {
		fmt.Println("Error unmarshalling JSON:", err)
		return
	}

	if result.Code != 0 {
		fmt.Println("未找到相关视频")
		return
	}

	videoInfo = VideoInfo{
		Bvid:      result.Data.Bvid,
		Aid:       result.Data.Aid,
		Title:     result.Data.Title,
		Desc:      result.Data.Desc,
		Videos:    result.Data.Videos,
		Pic:       result.Data.Pic,
		OwnerMid:  result.Data.Owner.Mid,
		OwnerName: result.Data.Owner.Name,
		OwnerFace: result.Data.Owner.Face,
		Pages:     result.Data.Pages,
		Stat: VideoStat{
			Like:     result.Data.Stat.Like,
			Coin:     result.Data.Stat.Coin,
			Favorite: result.Data.Stat.Favorite,
			View:     result.Data.Stat.View,
		},
	}
	for _, st := range result.Data.Staff {
		videoInfo.Staff = append(videoInfo.Staff, StaffMember{
			Mid: st.Mid, Name: st.Name, Title: st.Title, Face: st.Face,
		})
	}

	return videoInfo
}

// ----------- end - getCList -----------

// ----------- begin - getUrlByCid -----------

type PlayURLInfo struct {
	URL string `json:"url"`
}

func (bl *BL) GetUrlByCid(aid int, cid int) (ret PlayURLInfo) {
	if cid == 0 {
		return
	}
	url := fmt.Sprintf("https://api.bilibili.com/x/player/playurl?avid=%d&cid=%d&qn=0&type=json&platform=html5", aid, cid)

	// 添加 header
	req, err := http.NewRequest("GET", url, nil)
	// resp, err := client.Get(url)
	if err != nil {
		// fmt.Println(err.Error())
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Host", "api.bilibili.com")

	resp, err := fetchImageClient.Do(req)
	if err != nil {
		// fmt.Println(err.Error())
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}

	var result struct {
		Code int `json:"code"`
		Data struct {
			Durl []struct {
				URL string `json:"url"`
			} `json:"durl"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &result)
	if err != nil {
		return
	}

	if result.Code != 0 {
		return
	}

	if len(result.Data.Durl) == 0 {
		return
	}

	return PlayURLInfo{URL: result.Data.Durl[0].URL}
}

// ----------- end - getUrlByCid -----------

// ----------- begin - getDashAudioByCid -----------

// DashAudio 是 DASH 音轨的一条候选（playurl 的 data.dash.audio[]）。
// Codecs 是挑轨的唯一依据：mp4a.40.2 才是解码器能解的 AAC-LC。
type DashAudio struct {
	ID        int    `json:"id"`
	BaseURL   string `json:"baseUrl"`
	Codecs    string `json:"codecs"`
	Bandwidth int    `json:"bandwidth"`
}

// GetDashAudioByCid 取 DASH 里能解码的 AAC-LC 音轨（audio-only m4s）。
//
// 360P 合流（GetUrlByCid 的 durl）在部分稿件里用 HE-AAC（mp4a.40.5，
// AAC-LC + SBR）省码率，纯 Go 解码器明确不支持 SBR，起播就会报「音频解码
// 失败」。DASH 音轨自带 codecs 字段，能明确挑出真正的 AAC-LC；同时它是独立
// 音轨，不再顺带下载整段 360P 视频。
//
// 只认 mp4a.40.2；HE-AAC/HE-AACv2（40.5/40.29）、Dolby（ec-3）、
// Hi-Res（fLaC）都跳过。同一 codec 取码率最高的一条；没有可用的返回空，
// 由调用方退回合流地址。
func (bl *BL) GetDashAudioByCid(aid int, cid int) (ret PlayURLInfo) {
	if cid == 0 {
		return
	}
	// fnval=16 才返回 dash；qn=0 表示不关心视频清晰度（只要音轨）。
	url := fmt.Sprintf("https://api.bilibili.com/x/player/playurl?avid=%d&cid=%d&qn=0&fnval=16&fourk=1&type=json", aid, cid)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Host", "api.bilibili.com")

	resp, err := fetchImageClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}

	var result struct {
		Code int `json:"code"`
		Data struct {
			Dash struct {
				Audio []DashAudio `json:"audio"`
			} `json:"dash"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return
	}
	if result.Code != 0 {
		return
	}
	return PlayURLInfo{URL: pickDashAudioURL(result.Data.Dash.Audio)}
}

// pickDashAudioURL 从 DASH 音轨列表里挑码率最高的 AAC-LC。
// 独立成纯函数是为了能脱网测挑轨规则（HE-AAC 的坑就在这里）。
func pickDashAudioURL(list []DashAudio) string {
	bestURL, bestBW := "", -1
	for _, a := range list {
		// 必须精确到 40.2（AAC-LC）。40.5/40.29 是 HE-AAC，解码器解不了。
		if !strings.HasPrefix(a.Codecs, "mp4a.40.2") || a.BaseURL == "" {
			continue
		}
		if a.Bandwidth > bestBW {
			bestURL, bestBW = a.BaseURL, a.Bandwidth
		}
	}
	return bestURL
}

// ----------- end - getDashAudioByCid -----------

// ----------- begin - getLoginQRCodeStatus -----------
type QRCodeStatusResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Code   int    `json:"code"`
		Cookie string `json:"cookie"`
	} `json:"data"`
}

func (bl *BL) GetLoginQRCodeStatus() (status bool) {
	// 注意：这里**不能**再用 LoginStatus 当守卫。LoginStatus 表示「已登录」，
	// 而轮询发生在登录之前，加了守卫就永远 poll 不出来（旧移植遗留的 bug）。
	// 轮询节奏由调用方控制，这里立即返回，不做 time.Sleep 阻塞。
	if QrCocdeKey == "" {
		return false
	}

	options := struct {
		Method string
		URL    string
		Header http.Header
	}{
		Method: "GET",
		URL:    "https://passport.bilibili.com/x/passport-login/web/qrcode/poll?qrcode_key=" + QrCocdeKey,
		Header: http.Header{
			"User-Agent": []string{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36"},
		},
	}

	// 创建一个 channel 来模拟 Promise 的 resolve/reject
	client := &http.Client{}
	req, err := http.NewRequest(options.Method, options.URL, nil)
	if err != nil {
		return
	}

	for key, values := range options.Header {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}

	var qrCodeStatus QRCodeStatusResponse
	err = json.Unmarshal(body, &qrCodeStatus)
	if err != nil {
		return
	}

	switch qrCodeStatus.Data.Code {
	case 0:
		cookie := strings.Join(resp.Header["Set-Cookie"], "; ")
		fmt.Println("二维码扫描成功")
		bl.SetSESSDATA(cookie)
		return true
	case 86038:
		fmt.Println("二维码已失效")
		return false
	default:
		fmt.Println("二维码扫描中...")
		return false
	}
}

// ----------- end - getLoginQRCodeStatus -----------

// ----------- begin - getBLUserInfo -----------
type UserInfo struct {
	Uname string `json:"uname"`
	Face  string `json:"face"`
	Mid   int    `json:"mid"`
}

func (bl *BL) GetBLUserInfo() *UserInfo {
	// getBLUserInfo 是一个 Go 函数，用于获取 Bilibili 用户信息
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return nil
	}

	url := "https://api.bilibili.com/x/web-interface/nav"
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	var apiResponse struct {
		Code int      `json:"code"`
		Data UserInfo `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil
	}

	if apiResponse.Code != 0 {
		return nil
	}

	userInfo := &UserInfo{
		Uname: apiResponse.Data.Uname,
		Face:  apiResponse.Data.Face,
		Mid:   apiResponse.Data.Mid,
	}

	SetItem("uname", userInfo.Uname)
	SetItem("face", userInfo.Face)
	SetItem("mid", userInfo.Mid)

	return userInfo
}

// ----------- end - getBLUserInfo -----------

// SessionValid 用 nav 接口确认当前 cookie 还在不在有效期。
//
// 返回 (valid, checked)：checked 为假表示**没能得到结论**（网络不通 / 响应坏），
// 调用方不应据此改动登录态；checked 为真且 valid 为假时，cookie 一定是失效了
// （nav 回 -101，即账号未登录）。
//
// 为什么要它：本地只在 KV 里存了 uname，启动时拿它当「已登录」的证据。SESSDATA
// 过期后这个假设一直错着 —— 用户 2026-11-11 报「动态列表加载报错，登录了也还是
// 报错」，就是启动时没校验、每个列表各自撞一次 -101。
func (bl *BL) SessionValid() (valid, checked bool) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, true // 没有 cookie 就是没登录，这是个确定的结论
	}
	req, err := http.NewRequest("GET", "https://api.bilibili.com/x/web-interface/nav", nil)
	if err != nil {
		return false, false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, false
	}
	var apiResponse struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return false, false
	}
	return sessionVerdict(apiResponse.Code)
}

// sessionVerdict 把 nav 的 code 折成 (valid, checked)：
//
//	0      有效
//	-101   已失效（账号未登录 / cookie 过期）
//	其它   不当作结论（风控 -352、-400 之类都可能是暂时的）
func sessionVerdict(code int) (valid, checked bool) {
	switch code {
	case 0:
		return true, true
	case -101:
		return false, true
	}
	return false, false
}

// ----------- begin - getBLFeedList -----------
type FeedList struct {
	Items   []interface{} `json:"items"`
	HasMore bool          `json:"has_more"`
	Offset  string        `json:"offset"`
}

func (bl *BL) GetBLFeedList(offset string) (*FeedList, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return &FeedList{
			Items:   []interface{}{},
			HasMore: false,
			Offset:  "",
		}, nil
	}

	apiUrl := "https://api.bilibili.com/x/polymer/web-dynamic/v1/feed/all"
	params := url.Values{}
	params.Add("type", "video")
	if len(offset) > 0 {
		params.Add("offset", offset)
	}

	req, err := http.NewRequest("GET", apiUrl+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items   []interface{} `json:"items"`
			HasMore bool          `json:"has_more"`
			Offset  string        `json:"offset"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, err
	}

	if apiResponse.Code != 0 {
		return nil, apiError(apiResponse.Code, apiResponse.Message)
	}

	feedList := &FeedList{
		Items:   apiResponse.Data.Items,
		HasMore: apiResponse.Data.HasMore,
		Offset:  apiResponse.Data.Offset,
	}

	return feedList, nil
}

// ----------- end - getBLFeedList -----------

// ----------- begin - getBLRCMDList -----------
type RCMDList struct {
	Items   []interface{} `json:"items"`
	HasMore bool          `json:"has_more"`
	Page    int           `json:"page"`
}

func (bl *BL) GetBLRCMDList(page int) (*RCMDList, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return &RCMDList{
			Items:   []interface{}{},
			HasMore: false,
			Page:    page,
		}, nil
	}

	apiUrl := "https://api.bilibili.com/x/web-interface/wbi/index/top/feed/rcmd"
	params := url.Values{}
	// 推荐通过刷新序号续批；不传时下一页可能仍命中相同的首批内容。
	params.Add("fresh_idx", strconv.Itoa(page))
	params.Add("fresh_idx_1h", strconv.Itoa(page))
	params.Add("ps", "20")

	req, err := http.NewRequest("GET", apiUrl+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Item []interface{} `json:"item"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, err
	}

	if apiResponse.Code != 0 {
		return nil, apiError(apiResponse.Code, apiResponse.Message)
	}

	rcmdList := &RCMDList{
		Items:   apiResponse.Data.Item,
		HasMore: len(apiResponse.Data.Item) > 0,
		Page:    page,
	}

	return rcmdList, nil
}

// ----------- end - getBLRCMDList -----------

// ----------- begin - getBLFavFolderList -----------
type FolderListResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		List []interface{} `json:"list"`
	} `json:"data"`
}

func (bl *BL) GetBLFavFolderList() ([]interface{}, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return nil, nil
	}

	mid, _ := NumberToString(GetItem("mid"))
	baseURL := "https://api.bilibili.com/x/v3/fav/folder/created/list-all"
	params := url.Values{}
	params.Add("up_mid", mid) // Replace with actual logic to get mid
	params.Add("type", "2")

	client := &http.Client{}
	req, err := http.NewRequest("GET", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var folderListResponse FolderListResponse
	err = json.Unmarshal(body, &folderListResponse)
	if err != nil {
		return nil, err
	}

	if folderListResponse.Code != 0 {
		return nil, apiError(folderListResponse.Code, folderListResponse.Message)
	}

	return folderListResponse.Data.List, nil
}

// ----------- end - getBLFavFolderList -----------

// ----------- begin - getBLFavFolderListDetail -----------
type FolderDetailResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Medias  []interface{} `json:"medias"`
		HasMore bool          `json:"has_more"`
	} `json:"data"`
}

func (bl *BL) GetBLFavFolderListDetail(fid int, page int) ([]interface{}, bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return nil, false, nil
	}

	baseURL := "https://api.bilibili.com/x/v3/fav/resource/list"
	params := url.Values{}
	params.Add("media_id", fmt.Sprintf("%d", fid))
	params.Add("type", "0")
	params.Add("ps", "20")
	params.Add("pn", fmt.Sprintf("%d", page))

	client := &http.Client{}
	req, err := http.NewRequest("GET", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, false, err
	}

	var folderDetailResponse FolderDetailResponse
	err = json.Unmarshal(body, &folderDetailResponse)
	if err != nil {
		return nil, false, err
	}

	if folderDetailResponse.Code != 0 {
		return nil, false, apiError(folderDetailResponse.Code, folderDetailResponse.Message)
	}

	return folderDetailResponse.Data.Medias, folderDetailResponse.Data.HasMore, nil
}

// ----------- end - getBLFavFolderListDetail -----------

// ----------- begin - likeVideo -----------
func (bl *BL) LikeVideo(bid string, like int) (bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, errors.New("未登录")
	}

	ticket, err := bl.GetBiliTicket("")
	if err != nil {
		return false, err
	}

	if bid == "" {
		return false, errors.New("未选择作品")
	}

	// 从cookie中获取bili_jct作为csrf
	csrfStart := strings.Index(cookie, "bili_jct=")
	if csrfStart == -1 {
		return false, errors.New("无法获取csrf")
	}
	csrfStart += 9 // "bili_jct="的长度
	csrfEnd := strings.Index(cookie[csrfStart:], ";")
	if csrfEnd == -1 {
		csrfEnd = len(cookie[csrfStart:])
	}
	csrfEnd = csrfEnd + csrfStart
	csrf := cookie[csrfStart:csrfEnd]

	baseURL := "https://api.bilibili.com/x/web-interface/archive/like"
	params := url.Values{}
	// 去掉bid中的开头的BV
	bid = strings.Replace(bid, "BV", "", 1)

	fmt.Println(bid, like, csrf)
	params.Add("bvid", bid)
	params.Add("like", fmt.Sprintf("%d", like)) // 1: 点赞, 2: 取消点赞
	params.Add("csrf", csrf)

	client := &http.Client{}
	req, err := http.NewRequest("POST", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("bili_ticket", ticket)

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	err = json.Unmarshal(body, &response)
	fmt.Println(response)
	if err != nil {
		return false, err
	}

	if response.Code != 0 {
		return false, errors.New(response.Message)
	}

	return true, nil
}

// ----------- end - likeVideo -----------

// ----------- begin - hasLiked -----------
func (bl *BL) HasLiked(bid string) (bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, errors.New("未登录")
	}

	if bid == "" {
		return false, errors.New("未选择作品")
	}

	baseURL := "https://api.bilibili.com/x/web-interface/archive/has/like"
	params := url.Values{}
	// 去掉bid中的开头的BV
	bid = strings.Replace(bid, "BV", "", 1)
	params.Add("bvid", bid)

	client := &http.Client{}
	req, err := http.NewRequest("GET", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var response struct {
		Code    int    `json:"code"`
		Data    int    `json:"data"`
		Message string `json:"message"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return false, err
	}

	if response.Code != 0 {
		return false, errors.New(response.Message)
	}

	return response.Data == 1, nil
}

// ----------- end - hasLiked -----------

// ----------- begin - coinVideo -----------
func (bl *BL) CoinVideo(bid string, multiply int) (bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, errors.New("未登录")
	}

	if bid == "" {
		return false, errors.New("未选择作品")
	}

	// 从cookie中获取bili_jct作为csrf
	csrfStart := strings.Index(cookie, "bili_jct=")
	if csrfStart == -1 {
		return false, errors.New("无法获取csrf")
	}
	csrfStart += 9 // "bili_jct="的长度
	csrfEnd := strings.Index(cookie[csrfStart:], ";")
	if csrfEnd == -1 {
		csrfEnd = len(cookie[csrfStart:])
	}
	csrfEnd = csrfEnd + csrfStart
	csrf := cookie[csrfStart:csrfEnd]

	baseURL := "https://api.bilibili.com/x/web-interface/coin/add"
	params := url.Values{}
	// 去掉bid中的开头的BV
	bid = strings.Replace(bid, "BV", "", 1)
	params.Add("bvid", bid)
	params.Add("multiply", fmt.Sprintf("%d", multiply)) // 投币数量
	params.Add("csrf", csrf)
	params.Add("select_like", "0") // 是否同时点赞，0：不点赞，1：同时点赞

	client := &http.Client{}
	req, err := http.NewRequest("POST", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return false, err
	}

	if response.Code != 0 {
		return false, errors.New(response.Message)
	}

	return true, nil
}

// ----------- end - coinVideo -----------

// ----------- begin - hasCoin -----------
func (bl *BL) HasCoin(bid string) (int, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return 0, errors.New("未登录")
	}

	if bid == "" {
		return 0, errors.New("未选择作品")
	}

	baseURL := "https://api.bilibili.com/x/web-interface/archive/coins"
	params := url.Values{}
	// 去掉bid中的开头的BV
	bid = strings.Replace(bid, "BV", "", 1)
	params.Add("bvid", bid)

	client := &http.Client{}
	req, err := http.NewRequest("GET", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return 0, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Multiply int `json:"multiply"`
		} `json:"data"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return 0, err
	}

	if response.Code != 0 {
		return 0, errors.New(response.Message)
	}

	return response.Data.Multiply, nil
}

// ----------- end - hasCoin -----------

// ----------- begin - getUpVideoList -----------
func (bl *BL) GetUpVideoList(host_mid int, offset string) (*FeedList, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return &FeedList{
			Items:   []interface{}{},
			HasMore: false,
			Offset:  "",
		}, nil
	}

	apiUrl := "https://api.bilibili.com/x/polymer/web-dynamic/v1/feed/space"
	params := url.Values{}
	params.Add("type", "video")
	params.Add("host_mid", fmt.Sprintf("%d", host_mid))
	if len(offset) > 0 {
		params.Add("offset", offset)
	}

	req, err := http.NewRequest("GET", apiUrl+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items   []interface{} `json:"items"`
			HasMore bool          `json:"has_more"`
			Offset  string        `json:"offset"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, err
	}

	if apiResponse.Code != 0 {
		return nil, apiError(apiResponse.Code, apiResponse.Message)
	}

	feedList := &FeedList{
		Items:   apiResponse.Data.Items,
		HasMore: apiResponse.Data.HasMore,
		Offset:  apiResponse.Data.Offset,
	}

	return feedList, nil
}

// ----------- end - getUpVideoList -----------

// ----------- begin - proxyImage -----------
func (bl *BL) ProxyImage(urlStr string) string {
	if urlStr == "" {
		return ""
	}
	// 处理协议相对 URL
	if len(urlStr) > 2 && urlStr[:2] == "//" {
		urlStr = "https:" + urlStr
	}
	return "http://127.0.0.1:" + strconv.Itoa(ImageProxyPort) + "/image-proxy?url=" + url.QueryEscape(urlStr)
}

func (bl *BL) GetImageProxyPort() int {
	return ImageProxyPort
}

// FetchImage 通过 Wails binding 获取图片并返回 base64 data URL，绕过 HTTP 代理
func (bl *BL) FetchImage(url string) (string, error) {
	if url == "" {
		return "", errors.New("empty url")
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.bilibili.com/")

	resp, err := fetchImageClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upstream returned %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpeg"
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// ----------- end - proxyImage -----------

// ----------- begin - reportPlayProgress -----------
// ReportPlayProgress 上报视频播放进度
func (bl *BL) ReportPlayProgress(aid int, cid int, progress int) (bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, errors.New("未登录")
	}

	// 从cookie中获取bili_jct作为csrf
	csrfStart := strings.Index(cookie, "bili_jct=")
	if csrfStart == -1 {
		return false, errors.New("无法获取csrf")
	}
	csrfStart += 9 // "bili_jct="的长度
	csrfEnd := strings.Index(cookie[csrfStart:], ";")
	if csrfEnd == -1 {
		csrfEnd = len(cookie[csrfStart:])
	}
	csrfEnd = csrfEnd + csrfStart
	csrf := cookie[csrfStart:csrfEnd]

	baseURL := "https://api.bilibili.com/x/v2/history/report"
	params := url.Values{}
	params.Add("aid", fmt.Sprintf("%d", aid))
	params.Add("cid", fmt.Sprintf("%d", cid))
	params.Add("progress", fmt.Sprintf("%d", progress))
	params.Add("csrf", csrf)

	client := &http.Client{}
	req, err := http.NewRequest("POST", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return false, err
	}

	if response.Code != 0 {
		return false, errors.New(response.Message)
	}

	return true, nil
}

// ----------- end - reportPlayProgress -----------

// ----------- begin - getBLHistoryList -----------
type HistoryList struct {
	List   []interface{} `json:"list"`
	Cursor struct {
		Max      int    `json:"max"`
		ViewAt   int    `json:"view_at"`
		Business string `json:"business"`
	} `json:"cursor"`
}

func (bl *BL) GetBLHistoryList(max int, viewAt int, business string, ps int) (*HistoryList, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return &HistoryList{}, nil
	}

	apiUrl := "https://api.bilibili.com/x/web-interface/history/cursor"
	params := url.Values{}
	params.Add("type", "archive") //类型：稿件
	params.Add("max", fmt.Sprintf("%d", max))
	params.Add("view_at", fmt.Sprintf("%d", viewAt))
	if len(business) > 0 {
		params.Add("business", business)
	} else {
		params.Add("business", "archive")
	}
	if ps > 0 {
		params.Add("ps", fmt.Sprintf("%d", ps))
	} else {
		params.Add("ps", "20")
	}

	req, err := http.NewRequest("GET", apiUrl+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			List   []interface{} `json:"list"`
			Cursor struct {
				Max      int    `json:"max"`
				ViewAt   int    `json:"view_at"`
				Business string `json:"business"`
			} `json:"cursor"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, err
	}

	if apiResponse.Code != 0 {
		return nil, apiError(apiResponse.Code, apiResponse.Message)
	}

	historyList := &HistoryList{
		List:   apiResponse.Data.List,
		Cursor: apiResponse.Data.Cursor,
	}

	return historyList, nil
}

// ----------- end - getBLHistoryList -----------

// ----------- begin - getSeriesList -----------
type SeriesListResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Page struct {
			PageSize int `json:"page_size"`
			Total    int `json:"total"`
		} `json:"page"`
		ItemsLists struct {
			SeriesList  []json.RawMessage `json:"series_list"`
			SeasonsList []struct {
				Meta struct {
					Cover    string `json:"cover"`
					Mid      int    `json:"mid"`
					Name     string `json:"name"`
					Ptime    int    `json:"ptime"`
					SeasonID int    `json:"season_id"`
					Total    int    `json:"total"`
				} `json:"meta"`
			} `json:"seasons_list"`
		} `json:"items_lists"`
	} `json:"data"`
}

// GetSeriesList 返回完整的合集目录。目录没有滚动续页入口，两处调用方
// （合集 tab 与视频 tab 的辅助目录）都需要在这里拉完，而不是只取前 20 个。
func (bl *BL) GetSeriesList(mid int) ([]interface{}, error) {
	var result []interface{}
	seenPages := make(map[string]bool)
	seenIDs := make(map[int]bool)
	for page := 1; ; page++ {
		response, err := bl.getSeriesListPage(mid, page)
		if err != nil {
			return nil, err
		}
		if response == nil {
			return result, nil
		}
		data := response.Data
		if len(data.ItemsLists.SeasonsList)+len(data.ItemsLists.SeriesList) == 0 {
			return result, nil
		}
		// 包括只有旧版 series 的页：不能把「本页没有 season」误当作目录结束。
		// 记录整页内容，防止服务端忽略页码、重复返回同一页造成无限请求。
		key, _ := json.Marshal(data.ItemsLists)
		if seenPages[string(key)] {
			return result, nil
		}
		seenPages[string(key)] = true
		for _, item := range data.ItemsLists.SeasonsList {
			if !seenIDs[item.Meta.SeasonID] {
				seenIDs[item.Meta.SeasonID] = true
				result = append(result, item.Meta)
			}
		}
		if data.Page.Total > 0 && data.Page.PageSize > 0 && page*data.Page.PageSize >= data.Page.Total {
			return result, nil
		}
	}
}

func (bl *BL) getSeriesListPage(mid, page int) (*SeriesListResponse, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return nil, nil
	}

	baseURL := "https://api.bilibili.com/x/polymer/web-space/seasons_series_list"
	params := url.Values{}
	params.Add("mid", fmt.Sprintf("%d", mid))
	params.Add("page_num", strconv.Itoa(page))
	params.Add("page_size", "20")

	client := &http.Client{}
	req, err := http.NewRequest("GET", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://www.bilibili.com")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var seriesListResponse SeriesListResponse
	err = json.Unmarshal(body, &seriesListResponse)
	if err != nil {
		return nil, err
	}

	if seriesListResponse.Code != 0 {
		return nil, apiError(seriesListResponse.Code, seriesListResponse.Message)
	}

	return &seriesListResponse, nil
}

// ----------- end - getSeriesList -----------

// ----------- begin - getSeriesVideos -----------
type SeriesVideosResponse_Archive struct {
	Aid      int    `json:"aid"`
	Bvid     string `json:"bvid"`
	Title    string `json:"title"`
	Pubdate  int    `json:"pubdate"`
	Duration int    `json:"duration"`
	Pic      string `json:"pic"`
	Stat     struct {
		View int `json:"view"`
	} `json:"stat"`
}

type SeriesVideosResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Archives []SeriesVideosResponse_Archive `json:"archives"`
	} `json:"data"`
}

func (bl *BL) GetSeriesVideos(mid int, seriesId int, pageNum int) ([]SeriesVideosResponse_Archive, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return nil, nil
	}

	if pageNum < 1 {
		pageNum = 1
	}
	baseURL := "https://api.bilibili.com/x/polymer/web-space/seasons_archives_list"
	params := url.Values{}
	params.Add("mid", fmt.Sprintf("%d", mid))
	params.Add("season_id", fmt.Sprintf("%d", seriesId))
	params.Add("page_num", fmt.Sprintf("%d", pageNum))
	params.Add("page_size", "30")

	client := &http.Client{}
	req, err := http.NewRequest("GET", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var seriesVideosResponse SeriesVideosResponse
	err = json.Unmarshal(body, &seriesVideosResponse)
	if err != nil {
		return nil, err
	}

	if seriesVideosResponse.Code != 0 {
		return nil, apiError(seriesVideosResponse.Code, seriesVideosResponse.Message)
	}

	result := make([]SeriesVideosResponse_Archive, len(seriesVideosResponse.Data.Archives))
	copy(result, seriesVideosResponse.Data.Archives)

	return result, nil
}

// ----------- end - getSeriesVideos -----------

// ----------- begin - IsFollowing -----------
type FollowStatus struct {
	IsFollowing bool  `json:"is_following"`
	Follower    int64 `json:"follower"`
}

func (bl *BL) IsFollowing(mid int) (*FollowStatus, error) {
	if mid == 0 {
		return &FollowStatus{IsFollowing: false, Follower: 0}, nil
	}

	// 先获取粉丝数（不需要登录）- 使用 /x/relation/stat
	var follower int64 = 0
	statUrl := "https://api.bilibili.com/x/relation/stat"
	params := url.Values{}
	params.Add("vmid", fmt.Sprintf("%d", mid))

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest("GET", statUrl+"?"+params.Encode(), nil)
	if err == nil {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
		resp, err := client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			var statResp struct {
				Code int `json:"code"`
				Data struct {
					Follower int64 `json:"follower"`
				} `json:"data"`
			}
			json.Unmarshal(body, &statResp)
			if statResp.Code == 0 {
				follower = statResp.Data.Follower
			}
		}
	}

	// 检查是否关注自己
	currentMidStr := GetItem("mid")
	var currentMid int64
	switch v := currentMidStr.(type) {
	case float64:
		currentMid = int64(v)
	case string:
		currentMid, _ = strconv.ParseInt(v, 10, 64)
	case int:
		currentMid = int64(v)
	}
	if currentMid == int64(mid) {
		return &FollowStatus{IsFollowing: true, Follower: follower}, nil
	}

	// 使用 /x/relation 获取关注状态
	relationUrl := "https://api.bilibili.com/x/relation"
	params2 := url.Values{}
	params2.Add("fid", fmt.Sprintf("%d", mid))

	req2, _ := http.NewRequest("GET", relationUrl+"?"+params2.Encode(), nil)
	req2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	// 添加 SESSDATA cookie
	cookie := bl.GetSESSDATA()
	if cookie != "" {
		req2.Header.Set("Cookie", cookie)
	}

	resp2, err := client.Do(req2)
	if err != nil {
		return &FollowStatus{IsFollowing: false, Follower: follower}, nil
	}
	defer resp2.Body.Close()

	body, _ := io.ReadAll(resp2.Body)

	// 检查 API 返回
	var rawResp struct {
		Code int `json:"code"`
	}
	json.Unmarshal(body, &rawResp)
	if rawResp.Code != 0 {
		return &FollowStatus{IsFollowing: false, Follower: follower}, nil
	}

	// 解析关系数据
	var respData struct {
		Data struct {
			Attribute int `json:"attribute"`
		} `json:"data"`
	}
	json.Unmarshal(body, &respData)

	// attribute: 2=已关注, 1=被关注, 0=无关系
	isFollowing := respData.Data.Attribute == 2 || respData.Data.Attribute == 6

	return &FollowStatus{IsFollowing: isFollowing, Follower: follower}, nil
}

// ----------- end - IsFollowing -----------

// ----------- begin - Follow -----------
func (bl *BL) Follow(mid int) (bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, errors.New("未登录")
	}

	if mid == 0 {
		return false, errors.New("未指定UP主")
	}

	// 从cookie中获取bili_jct作为csrf
	csrfStart := strings.Index(cookie, "bili_jct=")
	if csrfStart == -1 {
		return false, errors.New("无法获取csrf")
	}
	csrfStart += 9 // "bili_jct="的长度
	csrfEnd := strings.Index(cookie[csrfStart:], ";")
	if csrfEnd == -1 {
		csrfEnd = len(cookie[csrfStart:])
	}
	csrfEnd = csrfEnd + csrfStart
	csrf := cookie[csrfStart:csrfEnd]

	baseURL := "https://api.bilibili.com/x/relation/modify"
	params := url.Values{}
	params.Add("fid", fmt.Sprintf("%d", mid))
	params.Add("act", "1") // 1: 关注
	params.Add("csrf", csrf)

	client := &http.Client{}
	req, err := http.NewRequest("POST", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return false, err
	}

	if response.Code != 0 {
		return false, errors.New(response.Message)
	}

	return true, nil
}

// ----------- end - Follow -----------

// ----------- begin - Unfollow -----------
func (bl *BL) Unfollow(mid int) (bool, error) {
	cookie := bl.GetSESSDATA()
	if cookie == "" {
		return false, errors.New("未登录")
	}

	if mid == 0 {
		return false, errors.New("未指定UP主")
	}

	// 从cookie中获取bili_jct作为csrf
	csrfStart := strings.Index(cookie, "bili_jct=")
	if csrfStart == -1 {
		return false, errors.New("无法获取csrf")
	}
	csrfStart += 9 // "bili_jct="的长度
	csrfEnd := strings.Index(cookie[csrfStart:], ";")
	if csrfEnd == -1 {
		csrfEnd = len(cookie[csrfStart:])
	}
	csrfEnd = csrfEnd + csrfStart
	csrf := cookie[csrfStart:csrfEnd]

	baseURL := "https://api.bilibili.com/x/relation/modify"
	params := url.Values{}
	params.Add("fid", fmt.Sprintf("%d", mid))
	params.Add("act", "2") // 2: 取消关注
	params.Add("csrf", csrf)

	client := &http.Client{}
	req, err := http.NewRequest("POST", baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return false, err
	}

	if response.Code != 0 {
		return false, errors.New(response.Message)
	}

	return true, nil
}

// ----------- end - Unfollow -----------

// ----------- begin - GetAppVersion -----------
type AppVersion struct {
	Version string `json:"version"`
	Build   int    `json:"build"`
}

func (bl *BL) GetAppVersion() *AppVersion {
	return &AppVersion{
		Version: Version,
		Build:   VersionNo,
	}
}

// ----------- end - GetAppVersion -----------

// ----------- begin - GetBLPopularList -----------
type PopularList struct {
	Items   []interface{} `json:"items"`
	HasMore bool          `json:"has_more"`
	NoMore  bool          `json:"no_more"`
	Page    int           `json:"page"`
}

func (bl *BL) GetBLPopularList(page int) (*PopularList, error) {
	cookie := bl.GetSESSDATA()

	apiUrl := "https://api.bilibili.com/x/web-interface/popular"
	params := url.Values{}
	params.Add("pn", fmt.Sprintf("%d", page))
	params.Add("ps", "20")

	req, err := http.NewRequest("GET", apiUrl+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			List   []interface{} `json:"list"`
			NoMore bool          `json:"no_more"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, err
	}

	if apiResponse.Code != 0 {
		return nil, errors.New(apiResponse.Message)
	}

	popularList := &PopularList{
		Items:   apiResponse.Data.List,
		HasMore: !apiResponse.Data.NoMore,
		NoMore:  apiResponse.Data.NoMore,
		Page:    page,
	}

	return popularList, nil
}

// ----------- end - GetBLPopularList -----------

// ----------- begin - Danmaku -----------
type DanmakuItem struct {
	Content    string  `json:"content"`
	Time       float64 `json:"time"`
	Type       int     `json:"type"`
	FontSize   int     `json:"fontSize"`
	Color      int     `json:"color"`
	SendTime   int64   `json:"sendTime"`
	PoolType   int     `json:"poolType"`
	SenderHash string  `json:"senderHash"`
	Dmid       int64   `json:"dmid"`
}

type DanmakuList struct {
	Items []DanmakuItem `json:"items"`
}

type DanmakuXMLItem struct {
	Content string `xml:",chardata"`
	P       string `xml:"p,attr"`
}

type DanmakuXML struct {
	Items []DanmakuXMLItem `xml:"d"`
}

func (bl *BL) GetDanmakuList(cid int) (*DanmakuList, error) {
	if cid == 0 {
		return &DanmakuList{Items: []DanmakuItem{}}, nil
	}

	url := fmt.Sprintf("https://comment.bilibili.com/%d.xml", cid)

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Accept-Encoding", "gzip, deflate")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	// 检查是否是 gzip 压缩
	var xmlData []byte
	contentEncoding := resp.Header.Get("Content-Encoding")
	if contentEncoding == "gzip" || (len(body) > 2 && body[0] == 0x1f && body[1] == 0x8b) {
		reader, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("gzip 解压失败: %v", err)
		}
		defer reader.Close()
		xmlData, err = io.ReadAll(reader)
		if err != nil {
			return nil, fmt.Errorf("读取 gzip 数据失败: %v", err)
		}
	} else if contentEncoding == "deflate" || (len(body) > 0 && body[0] == 0x78) {
		// deflate 压缩
		reader := flate.NewReader(bytes.NewReader(body))
		xmlData, err = io.ReadAll(reader)
		reader.Close()
		if err != nil {
			return nil, fmt.Errorf("deflate 解压失败: %v", err)
		}
	} else {
		// 可能是原始 XML
		xmlData = body
	}

	// 检查是否是有效 XML
	if len(xmlData) == 0 {
		return &DanmakuList{Items: []DanmakuItem{}}, nil
	}

	var result DanmakuXML
	err = xml.Unmarshal(xmlData, &result)
	if err != nil {
		return nil, fmt.Errorf("XML 解析失败: %v, 数据长度: %d", err, len(xmlData))
	}

	items := make([]DanmakuItem, 0, len(result.Items))
	for _, item := range result.Items {
		danmaku := parseDanmakuItem(item.Content, item.P)
		items = append(items, danmaku)
	}

	return &DanmakuList{Items: items}, nil
}

func parseDanmakuItem(content string, p string) DanmakuItem {
	danmaku := DanmakuItem{Content: content}

	parts := strings.Split(p, ",")
	if len(parts) >= 8 {
		if t, err := strconv.ParseFloat(parts[0], 64); err == nil {
			danmaku.Time = t
		}
		if t, err := strconv.Atoi(parts[1]); err == nil {
			danmaku.Type = t
		}
		if t, err := strconv.Atoi(parts[2]); err == nil {
			danmaku.FontSize = t
		}
		if t, err := strconv.ParseInt(parts[3], 10, 64); err == nil {
			danmaku.Color = int(t)
		}
		if t, err := strconv.ParseInt(parts[4], 10, 64); err == nil {
			danmaku.SendTime = t
		}
		if t, err := strconv.Atoi(parts[5]); err == nil {
			danmaku.PoolType = t
		}
		if len(parts) >= 7 {
			danmaku.SenderHash = parts[6]
		}
		if len(parts) >= 8 {
			if t, err := strconv.ParseInt(parts[7], 10, 64); err == nil {
				danmaku.Dmid = t
			}
		}
	}

	return danmaku
}

// ----------- end - Danmaku -----------

// ----------- begin - Reply/Comment -----------
type ReplyContent struct {
	Message string `json:"message"`
}

type ReplyItem struct {
	Rpid     int64        `json:"rpid"`
	Oid      int64        `json:"oid"`
	Type     int          `json:"type"`
	Mid      int64        `json:"mid"`
	Content  ReplyContent `json:"content"`
	SendTime int64        `json:"ctime"`
	Like     int          `json:"like"`
	Action   int          `json:"action"`
	Member   interface{}  `json:"member"`
	Replies  []ReplyItem  `json:"replies"`
	Root     int64        `json:"root"`
	Parent   int64        `json:"parent"`
}

type ReplyList struct {
	Items      []ReplyItem `json:"items"`
	HasMore    bool        `json:"has_more"`
	Next       int         `json:"next"`
	TotalCount int         `json:"total_count"`
}

func (bl *BL) GetReplyList(oid int64, page int) (*ReplyList, error) {
	if oid == 0 {
		return &ReplyList{Items: []ReplyItem{}, HasMore: false, Next: 0, TotalCount: 0}, nil
	}

	// 使用热度排序
	replyUrl := "https://api.bilibili.com/x/v2/reply"
	params := url.Values{}
	params.Add("pn", fmt.Sprintf("%d", page))
	params.Add("type", "1") // 1 = 视频
	params.Add("oid", fmt.Sprintf("%d", oid))
	params.Add("sort", "2") // 2 = 热度排序

	req, err := http.NewRequest("GET", replyUrl+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", chromeUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://www.bilibili.com/")
	// 添加 SESSDATA cookie
	cookie := bl.GetSESSDATA()
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	// 评论是 JSON API，不走强制 IPv4、绕过默认代理的图片客户端。
	resp, err := extraClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("评论接口返回 %d，请稍后重试", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Replies []ReplyItem `json:"replies"`
			Page    struct {
				Num   int `json:"num"`
				Size  int `json:"size"`
				Count int `json:"count"`
			} `json:"page"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, fmt.Errorf("评论响应格式异常：%w", err)
	}

	if apiResponse.Code != 0 {
		return nil, apiError(apiResponse.Code, apiResponse.Message)
	}

	hasMore := len(apiResponse.Data.Replies) > 0 && apiResponse.Data.Page.Num*apiResponse.Data.Page.Size < apiResponse.Data.Page.Count

	// 处理楼中楼 - 只取前两条作为预览
	items := make([]ReplyItem, 0, len(apiResponse.Data.Replies))
	for _, reply := range apiResponse.Data.Replies {
		// 限制楼中楼数量，避免数据过大
		if len(reply.Replies) > 3 {
			reply.Replies = reply.Replies[:3]
		}
		items = append(items, reply)
	}

	return &ReplyList{
		Items:      items,
		HasMore:    hasMore,
		Next:       apiResponse.Data.Page.Num + 1,
		TotalCount: apiResponse.Data.Page.Count,
	}, nil
}

// ----------- end - Reply/Comment -----------

// ----------- begin - Playlist persistence -----------

// GetPlaylist returns the stored playlist JSON string (empty if none)
func (bl *BL) GetPlaylist() string {
	val := GetItem("playlist")
	if val == nil {
		return ""
	}
	return val.(string)
}

// SetPlaylist stores the playlist JSON string
func (bl *BL) SetPlaylist(playlistJson string) {
	SetItem("playlist", playlistJson)
}

// GetPlaylistPlayMode returns the stored play mode ("sequence" or "shuffle")
func (bl *BL) GetPlaylistPlayMode() string {
	val := GetItem("playlist_play_mode")
	if val == nil {
		return "sequence"
	}
	return val.(string)
}

// SetPlaylistPlayMode stores the play mode
func (bl *BL) SetPlaylistPlayMode(mode string) {
	SetItem("playlist_play_mode", mode)
}

// ----------- end - Playlist persistence -----------

// absoluteURL 把 B 站返回的图片地址补全。pic 有时是协议相对的
// （"//i0.hdslb.com/..."），有时已经是完整 URL（"https://archive.biliimg.com/..."），
// 直接拼 "https:" 会得到 "https:https://..."。
func absoluteURL(u string) string {
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return "https://" + strings.TrimPrefix(u, "/")
}

// firstNonEmpty 返回第一个非空值，用于接口字段改名时的兼容。
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ----------- begin - getDashAVByCid -----------

// DashTrack 是 DASH 音画分片的一条轨道（video[] / audio[] 的公共形状）。
//
// 与 DashAudio 的区别：这里带上 SegmentBase（init 与 sidx 的字节区间）和
// 备用地址 —— 视频窗要把分片当 HLS 播（见 internal/dashhls），必须知道索引
// 在哪一段、第一条地址挂了还有哪几条可退。
type DashTrack struct {
	ID        int      `json:"id"`
	CodecID   int      `json:"codecid"`
	BaseURL   string   `json:"baseUrl"`
	BackupURL []string `json:"backupUrl"`
	Codecs    string   `json:"codecs"`
	MimeType  string   `json:"mimeType"`
	Bandwidth int      `json:"bandwidth"`
	Width     int      `json:"width"`
	Height    int      `json:"height"`
	// SegmentBase 的字段在接口里是首字母大写的（"Initialization" /
	// "indexRange"），json tag 必须照抄。
	SegmentBase struct {
		Initialization string `json:"Initialization"`
		IndexRange     string `json:"indexRange"`
	} `json:"SegmentBase"`
}

// Usable 报告这条轨道能不能拿去做 HLS：地址、init 区间、索引区间都得在。
func (t DashTrack) Usable() bool {
	return t.BaseURL != "" && t.SegmentBase.Initialization != "" && t.SegmentBase.IndexRange != ""
}

// VideoQuality 是视频窗「清晰度」里的一档：QN 是 B 站的清晰度 id
// （16=360P、32=480P、64=720P、80=1080P、112=1080P+、120=4K……），Label
// 是界面用的短标签。
type VideoQuality struct {
	QN    int    `json:"qn"`
	Label string `json:"label"`
}

// DashAVInfo 是一次 DASH playurl 的结果：可选的清晰度档位（按账号权限下发）
// + 选中的音画轨 + 时长。OK 为 false 时调用方退回合流，不要报错。
type DashAVInfo struct {
	Video    DashTrack
	Audio    DashTrack
	Duration float64
	// Qualities 是本次响应里账号实际能拿到的 AVC 档位（按清晰度从高到低）。
	// VideoCandidates 是原始视频轨列表（切清晰度时从这里按 qn 重选，
	// 不需要重新请求接口）。
	Qualities       []VideoQuality
	VideoCandidates []DashTrack
	Quality         int
	OK              bool
}

// GetDashAVByCidQn 取 DASH 的视频 + 音频轨道与可选清晰度（视频窗按分片播放）。
//
// 视频只挑 **AVC（avc1.）**：HEVC / AV1 在三个平台的原生播放器上能不能播
// 没有实测过，而视频窗要跨 Windows（Media Foundation）/ macOS（AVPlayer）/
// Linux（GStreamer）三条完全不同的解码栈。wantQN==0 时沿用旧默认（360P 优先，
// 否则最小 AVC）；wantQN>0 时按请求档位选，拿不到就退到不高于它的最高档
// （见 pickDashVideoTrackFor）。
//
// 清晰度权限：B 站按账号权限决定下发哪些轨道 —— 未登录通常只有 360P/480P，
// 登录后到 1080P，1080P+ / 4K 要大会员。所以这里：
//   - 请求带上登录 Cookie（SESSDATA）：不带的话登录用户也只拿得到游客档位；
//   - 带 try_look=1：这是 B 站网页版让游客试看高清晰度的标准参数，最终仍由
//     服务端按账号权限下发；
//   - 可选档位只从**实际返回的** dash.video 推（见 videoQualities），不拿
//     accept_quality / support_formats 当菜单 —— 那两项会把无权限的档位也
//     列出来（实测未登录时它们仍列出 1080P+）。
//
// 音频沿用既有规则（只认 mp4a.40.2 的 AAC-LC，取码率最高）：与
// pickDashAudioURL 同一个判据，这里只是同时把整条轨道交出去。
func (bl *BL) GetDashAVByCidQn(aid int, cid int, wantQN int) (info DashAVInfo) {
	if cid == 0 {
		return
	}
	if wantQN < 0 {
		wantQN = 0
	}
	url := fmt.Sprintf("https://api.bilibili.com/x/player/playurl?avid=%d&cid=%d&qn=%d&fnval=4048&fourk=1&try_look=1&type=json", aid, cid, wantQN)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.36")
	req.Header.Set("Host", "api.bilibili.com")
	req.Header.Set("Referer", "https://www.bilibili.com/")
	if cookie := bl.GetSESSDATA(); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := fetchImageClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			Dash struct {
				Duration float64     `json:"duration"`
				Video    []DashTrack `json:"video"`
				Audio    []DashTrack `json:"audio"`
			} `json:"dash"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return
	}
	if result.Code != 0 {
		return
	}
	info.Video = pickDashVideoTrackFor(result.Data.Dash.Video, wantQN)
	info.Audio = pickDashAudioTrack(result.Data.Dash.Audio)
	info.Duration = result.Data.Dash.Duration
	info.Qualities = videoQualities(result.Data.Dash.Video)
	info.VideoCandidates = result.Data.Dash.Video
	info.Quality = info.Video.ID
	if !info.Video.Usable() || !info.Audio.Usable() {
		return DashAVInfo{}
	}
	info.OK = true
	return info
}

// GetDashAVByCid 是旧的兼容入口（wantQN=0，默认 360P 优先），供探针 /
// 既有测试与兼容调用使用；新代码用 GetDashAVByCidQn。
func (bl *BL) GetDashAVByCid(aid int, cid int) (video, audio DashTrack, duration float64, ok bool) {
	info := bl.GetDashAVByCidQn(aid, cid, 0)
	return info.Video, info.Audio, info.Duration, info.OK
}

// pickDashVideoTrack 从候选里挑一条 AVC 视频轨：360P（id=16）优先，否则取
// 分辨率最小的 AVC（少下一点是一点），再否则取 id 最小的。
//
// 纯函数，便于脱网钉住「不选 HEVC / AV1」这条判据。
func pickDashVideoTrack(list []DashTrack) DashTrack {
	return pickDashVideoTrackFor(list, 0)
}

// PickDashVideoTrack 是 pickDashVideoTrackFor 的导出入口：app 层把一次
// playurl 的候选轨道缓存下来，切换清晰度时重选轨道而不再请求接口。
func PickDashVideoTrack(list []DashTrack, wantQN int) DashTrack {
	return pickDashVideoTrackFor(list, wantQN)
}

// VideoQualities 是 videoQualities 的导出入口（同上：从缓存的候选轨道重建
// 可选档位列表）。
func VideoQualities(list []DashTrack) []VideoQuality {
	return videoQualities(list)
}

// pickDashVideoTrackFor 在候选里挑一条 AVC 视频轨：
//   - wantQN==0：360P（id=16）优先，否则分辨率最小的 AVC（与旧行为一致）；
//   - wantQN>0：id 精确匹配优先；当前账号 / 稿件没有这一档就退到不高于它
//     的最高档（B 站无权限时只会降档下发）；再没有就取最低可用档。
func pickDashVideoTrackFor(list []DashTrack, wantQN int) DashTrack {
	if wantQN == 0 {
		var best DashTrack
		found := false
		for _, v := range list {
			if !strings.HasPrefix(v.Codecs, "avc1.") || !v.Usable() {
				continue
			}
			if !found || betterVideo(v, best) {
				best, found = v, true
			}
		}
		return best
	}
	var (
		exact     DashTrack
		hasExact  bool
		lower     DashTrack
		hasLower  bool
		lowest    DashTrack
		hasLowest bool
	)
	for _, v := range list {
		if !strings.HasPrefix(v.Codecs, "avc1.") || !v.Usable() {
			continue
		}
		if v.ID == wantQN {
			if !hasExact || v.Bandwidth > exact.Bandwidth {
				exact, hasExact = v, true
			}
		}
		if v.ID < wantQN {
			if !hasLower || v.ID > lower.ID || (v.ID == lower.ID && v.Bandwidth > lower.Bandwidth) {
				lower, hasLower = v, true
			}
		}
		if !hasLowest || v.ID < lowest.ID || (v.ID == lowest.ID && v.Bandwidth > lowest.Bandwidth) {
			lowest, hasLowest = v, true
		}
	}
	switch {
	case hasExact:
		return exact
	case hasLower:
		return lower
	case hasLowest:
		return lowest
	}
	return DashTrack{}
}

// betterVideo 报告 a 是否比 b 更该被选（wantQN==0 的默认规则）。
func betterVideo(a, b DashTrack) bool {
	// 360P 优先：与 platform=html5 合流给出的清晰度一致。
	if (a.ID == 16) != (b.ID == 16) {
		return a.ID == 16
	}
	pa, pb := a.Width*a.Height, b.Width*b.Height
	if pa != pb {
		return pa < pb
	}
	return a.ID < b.ID
}

// videoQualities 从实际返回的视频轨里推出可选清晰度：只列真有可用 AVC 轨
// 的档位，去重后按清晰度从高到低排。
//
// 为什么不用响应里的 accept_quality / support_formats 当菜单：那两项把
// 当前账号无权限的档位也列出来（实测未登录仍列出 1080P+），会给出点了也
// 播不了的选项；dash.video 里的轨道才是服务端按权限真正下发的。
func videoQualities(list []DashTrack) []VideoQuality {
	seen := map[int]bool{}
	out := make([]VideoQuality, 0, 4)
	for _, v := range list {
		if !strings.HasPrefix(v.Codecs, "avc1.") || !v.Usable() || seen[v.ID] {
			continue
		}
		seen[v.ID] = true
		out = append(out, VideoQuality{QN: v.ID, Label: qualityLabel(v.ID, v.Height)})
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := qnRank(out[i].QN), qnRank(out[j].QN)
		if ri != rj {
			return ri > rj
		}
		return out[i].QN > out[j].QN
	})
	return out
}

// qnRank 是清晰度排序用的档位（越大越高）。不认识的 qn 按数值排兜底。
func qnRank(qn int) int {
	switch qn {
	case 6:
		return 10
	case 16:
		return 16
	case 32:
		return 32
	case 64:
		return 64
	case 74:
		return 66
	case 80:
		return 80
	case 112:
		return 82
	case 116:
		return 84
	case 120:
		return 120
	case 125:
		return 122
	case 126:
		return 124
	case 127:
		return 127
	}
	// 不认识的 qn 排在已知档位之后（更可能是个别活动的特殊档），只做稳定兜底。
	return 0
}

// videoQualityLabels 是 B 站标准 qn 的短标签（设置面板按钮用）。
var videoQualityLabels = map[int]string{
	6:   "240P",
	16:  "360P",
	32:  "480P",
	64:  "720P",
	74:  "720P60",
	80:  "1080P",
	112: "1080P+",
	116: "1080P60",
	120: "4K",
	125: "HDR",
	126: "杜比",
	127: "8K",
}

// qualityLabel 返回清晰度标签；表里没有的按轨道高度兜底。
func qualityLabel(qn, height int) string {
	if l, ok := videoQualityLabels[qn]; ok {
		return l
	}
	if height > 0 {
		return fmt.Sprintf("%dP", height)
	}
	return fmt.Sprintf("Q%d", qn)
}

// pickDashAudioTrack 挑 AAC-LC 音轨（码率最高），判据与 pickDashAudioURL 一致。
func pickDashAudioTrack(list []DashTrack) DashTrack {
	var best DashTrack
	found := false
	for _, a := range list {
		if !strings.HasPrefix(a.Codecs, "mp4a.40.2") || !a.Usable() {
			continue
		}
		if !found || a.Bandwidth > best.Bandwidth {
			best, found = a, true
		}
	}
	return best
}

// ----------- end - getDashAVByCid -----------
