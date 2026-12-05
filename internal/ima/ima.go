package ima

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const apiHost = "https://ima.qq.com"

// FileKind -> (media_type, content_type, sizeLimit)
var extMap = map[string]struct {
	MediaType int
	Content   string
	Limit     int64
}{
	"pdf": {1, "application/pdf", 200 << 20},
	"doc": {3, "application/msword", 200 << 20},
	"docx": {3, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 200 << 20},
	"ppt": {4, "application/vnd.ms-powerpoint", 200 << 20},
	"pptx": {4, "application/vnd.openxmlformats-officedocument.presentationml.presentation", 200 << 20},
	"xls": {5, "application/vnd.ms-excel", 10 << 20},
	"xlsx": {5, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", 10 << 20},
	"csv": {5, "text/csv", 10 << 20},
	"md": {7, "text/markdown", 10 << 20},
	"markdown": {7, "text/markdown", 10 << 20},
	"png": {9, "image/png", 30 << 20},
	"jpg": {9, "image/jpeg", 30 << 20},
	"jpeg": {9, "image/jpeg", 30 << 20},
	"webp": {9, "image/webp", 30 << 20},
	"txt": {13, "text/plain", 10 << 20},
	"xmind": {14, "application/x-xmind", 10 << 20},
	"mp3": {15, "audio/mpeg", 200 << 20},
	"m4a": {15, "audio/x-m4a", 200 << 20},
	"wav": {15, "audio/wav", 200 << 20},
	"aac": {15, "audio/aac", 200 << 20},
	"html": {20, "text/html", 20 << 20},
	"htm": {20, "text/html", 20 << 20},
	"epub": {21, "application/epub+zip", 50 << 20},
}

// SupportedExts 返回所有支持格式（供 help 展示）。
func SupportedExts() []string {
	out := make([]string, 0, len(extMap))
	for k := range extMap {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Kind 判断文件的 IMA 类型；不支持返回 ok=false。
func Kind(path string) (mediaType int, contentType string, limit int64, ok bool) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	v, found := extMap[ext]
	if !found {
		return 0, "", 0, false
	}
	return v.MediaType, v.Content, v.Limit, true
}

// Client 是 IMA OpenAPI 客户端。
type Client struct {
	KBID     string
	ClientID string
	APIKey   string
	Folder   string
	Throttle time.Duration
	cooldown time.Duration
	Limiter *Limiter      // 自适应限速器（常驻模式核心）
	lastRateLimited bool // 上一次 API 是否命中限流
	folderCache map[string]string
	client *http.Client
}

func New(kbID, clientID, apiKey, folder string, throttleMS int) *Client {
	return &Client{
		KBID: kbID, ClientID: clientID, APIKey: apiKey, Folder: folder,
		Throttle: time.Duration(throttleMS) * time.Millisecond,
		Limiter: NewLimiter(throttleMS),
		folderCache: map[string]string{},
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

// api 调用 IMA OpenAPI，403/429 自适应退避。
func (c *Client) api(path string, body map[string]interface{}) (map[string]interface{}, error) {
	data, _ := json.Marshal(body)
	var last error
	for i := 0; i < 6; i++ {
		req, err := http.NewRequest("POST", apiHost+"/"+path, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("ima-openapi-clientid", c.ClientID)
		req.Header.Set("ima-openapi-apikey", c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.client.Do(req)
		if err != nil {
			last = err
			c.cooldown = min(c.cooldown+2*time.Second, 45*time.Second)
			time.Sleep(min(time.Duration(i+1)*2*time.Second, 45*time.Second))
			continue
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		// FIX v2.1.2 (P3): 鉴权类错误(401/403)立即返回，不再退避重试——重试无意义，
		// 只会拖慢约45秒并掩盖真实原因。仅 429/5xx 才视为可重试的限流/瞬时故障。
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return nil, fmt.Errorf("API %s HTTP %d: 凭证无此接口权限或出口被拒（不重试）: %s", path, resp.StatusCode, string(raw[:minLen(len(raw), 160)]))
		}
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			last = fmt.Errorf("HTTP %d", resp.StatusCode)
			c.lastRateLimited = true
			c.cooldown = min(c.cooldown+3*time.Second, 45*time.Second)
			time.Sleep(c.cooldown)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("API %s HTTP %d: %s", path, resp.StatusCode, string(raw[:minLen(len(raw), 200)]))
		}
		var res map[string]interface{}
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, fmt.Errorf("API %s 解析失败: %w", path, err)
		}
		if code, ok := res["code"].(float64); ok && code != 0 {
			return nil, fmt.Errorf("API %s code=%v msg=%v", path, res["code"], res["msg"])
		}
		if c.cooldown > 0 {
			c.cooldown -= 500 * time.Millisecond
		}
		dataObj, _ := res["data"].(map[string]interface{})
		return dataObj, nil
	}
	return nil, fmt.Errorf("API %s 重试 6 次仍失败: %v", path, last)
}

// ListChildren 列文件夹下条目。返回 (title, mediaID, mediaType)。
func (c *Client) ListChildren(folderID string) ([]Item, error) {
	out := []Item{}
	cursor := ""
	for {
		body := map[string]interface{}{
			"knowledge_base_id": c.KBID, "folder_id": folderID, "cursor": cursor, "limit": 50,
		}
		data, err := c.api("openapi/wiki/v1/get_knowledge_list", body)
		if err != nil {
			return nil, err
		}
		if list, ok := data["knowledge_list"].([]interface{}); ok {
			for _, raw := range list {
				it, _ := raw.(map[string]interface{})
				out = append(out, Item{
					Title:     str(it["title"]),
					MediaID:   str(it["media_id"]),
					MediaType: int(num(it["media_type"])),
				})
			}
		}
		if end, _ := data["is_end"].(bool); end {
			break
		}
		next := str(data["next_cursor"])
		if next == "" {
			break
		}
		cursor = next
	}
	return out, nil
}

// Item 是知识库条目。
type Item struct {
	Title     string
	MediaID   string
	MediaType int
}

// EnsureFolder 幂等创建文件夹，返回 media_id。
func (c *Client) EnsureFolder(name, parent string) (string, error) {
	key := parent + "/" + name
	if id, ok := c.folderCache[key]; ok {
		return id, nil
	}
	body := map[string]interface{}{"knowledge_base_id": c.KBID, "name": name}
	if parent != "" {
		body["folder_id"] = parent
	}
	// FIX v2.1.2 (P0): 先查后建——先用 ListChildren 找同父下同名 folder，命中即复用，
	// 避免旧实现每次 create_folder 产生同名不同 id 的孤立实例（imadir id 漂移、imamv 假阳性）。
	if existing, e := c.ListChildren(parent); e == nil {
		for _, it := range existing {
			if it.MediaType == 99 && it.Title == name {
				c.folderCache[key] = it.MediaID
				return it.MediaID, nil
			}
		}
	}
	data, err := c.api("openapi/wiki/v1/create_folder", body)
	var createErr error
	if err != nil {
		createErr = err
	}
	if err == nil {
		if id := str(data["media_id"]); id != "" {
			c.folderCache[key] = id
			return id, nil
		}
	}
	// 已存在则列出查找；后端新建文件夹可能有短暂一致性延迟，222000 时重试。
	var children []Item
	for attempt := 0; attempt < 4; attempt++ {
		children, err = c.ListChildren(parent)
		if err == nil {
			break
		}
		if !strings.Contains(err.Error(), "222000") {
			return "", err
		}
		// 文件夹尚未在后端可见，稍等重试（同时重试创建一次）
		time.Sleep(time.Duration(300*(attempt+1)) * time.Millisecond)
		if retryData, e2 := c.api("openapi/wiki/v1/create_folder", body); e2 == nil {
			if id := str(retryData["media_id"]); id != "" {
				c.folderCache[key] = id
				return id, nil
			}
		}
	}
	if err != nil {
		return "", err
	}
	for _, it := range children {
		if it.MediaType == 99 && it.Title == name {
			c.folderCache[key] = it.MediaID
			return it.MediaID, nil
		}
	}
	return "", fmt.Errorf("无法创建/定位文件夹: %s (创建错误: %v)", name, createErr)
}

// ResolveFolder 把 "a/b/c" 解析为 media_id。
func (c *Client) ResolveFolder(path string) (string, error) {
	fid := ""
	for _, part := range strings.Split(path, "/") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := c.EnsureFolder(part, fid)
		if err != nil {
			return "", err
		}
		fid = id
		time.Sleep(50 * time.Millisecond)
	}
	return fid, nil
}

// UploadOne 上传单个文件（查重→create_media→COS→add_knowledge）。返回最终文件名。
func (c *Client) UploadOne(path, folderID string) (string, error) {
	return c.UploadOneAs(path, folderID, filepath.Base(path))
}

// UploadOneAs 同 UploadOne，但允许指定入库显示名（超深层级降级时用于保留层级标记）。
func (c *Client) UploadOneAs(path, folderID, displayName string) (string, error) {
	mt, ct, limit, ok := Kind(path)
	if !ok {
		return "", fmt.Errorf("不支持的文件类型: %s", filepath.Ext(path))
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() > limit {
		return "", fmt.Errorf("文件超限 %.1fMB > %.0fMB", float64(info.Size())/(1<<20), float64(limit)/(1<<20))
	}
	name := displayName
	if name == "" {
		name = filepath.Base(path)
	}
	// 查重
	body := map[string]interface{}{
		"params":            []interface{}{map[string]interface{}{"name": name, "media_type": mt}},
		"knowledge_base_id": c.KBID,
	}
	if folderID != "" {
		body["folder_id"] = folderID
	}
	chk, err := c.api("openapi/wiki/v1/check_repeated_names", body)
	if err == nil {
		if results, ok := chk["results"].([]interface{}); ok && len(results) > 0 {
			if r, ok := results[0].(map[string]interface{}); ok {
				if rep, _ := r["is_repeated"].(bool); rep {
					ext := filepath.Ext(name)
					stem := strings.TrimSuffix(name, ext)
					name = fmt.Sprintf("%s_%s%s", stem, time.Now().Format("20060102_150405"), ext)
				}
			}
		}
	}
	// create_media
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	d, err := c.api("openapi/wiki/v1/create_media", map[string]interface{}{
		"media_type": mt, "file_name": name, "file_size": info.Size(), "content_type": ct,
		"knowledge_base_id": c.KBID, "file_ext": ext,
	})
	if err != nil {
		return "", err
	}
	cred, ok := d["cos_credential"].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("create_media 未返回 cos_credential")
	}
	mediaID := str(d["media_id"])
	// COS 上传
	if err := cosPut(path, cred, ct); err != nil {
		return "", err
	}
	// add_knowledge
	body = map[string]interface{}{
		"media_type": mt, "media_id": mediaID, "title": name, "knowledge_base_id": c.KBID,
	}
	if folderID != "" {
		body["folder_id"] = folderID
	}
	if _, err := c.api("openapi/wiki/v1/add_knowledge", body); err != nil {
		return "", err
	}
	return name, nil
}

// ---------- COS HMAC-SHA1 签名 ----------
func hmacSHA1(key, data string) string {
	h := hmac.New(sha1.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}
func sha1Hex(s string) string {
	h := sha1.New()
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}
func cosAuth(sid, skey, method, pathname string, headers map[string]string, start, end string) string {
	kt := start + ";" + end
	signKey := hmacSHA1(skey, kt)
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	hh := []string{}
	for _, k := range keys {
		hh = append(hh, strings.ToLower(k)+"="+url.QueryEscape(headers[k]))
	}
	hs := strings.ToLower(method) + "\n" + pathname + "\n\n" + strings.Join(hh, "&") + "\n"
	sts := "sha1\n" + kt + "\n" + sha1Hex(hs) + "\n"
	sig := hmacSHA1(signKey, sts)
	hl := strings.Join(keysLower(keys), ";")
	return strings.Join([]string{
		"q-sign-algorithm=sha1", "q-ak=" + sid, "q-sign-time=" + kt, "q-key-time=" + kt,
		"q-header-list=" + hl, "q-url-param-list=", "q-signature=" + sig,
	}, "&")
}
func keysLower(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = strings.ToLower(k)
	}
	return out
}
func cosPut(path string, cred map[string]interface{}, contentType string) error {
	bucket := str(cred["bucket_name"])
	region := str(cred["region"])
	cosKey := str(cred["cos_key"])
	if bucket == "" || cosKey == "" {
		return fmt.Errorf("cos_credential 缺字段")
	}
	host := bucket + ".cos." + region + ".myqcloud.com"
	pathname := "/" + cosKey
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	headers := map[string]string{"content-length": strconv.Itoa(len(data)), "host": host}
	start, end := str(cred["start_time"]), str(cred["expired_time"])
	auth := cosAuth(str(cred["secret_id"]), str(cred["secret_key"]), "PUT", pathname, headers, start, end)
	req, err := http.NewRequest("PUT", "https://"+host+pathname, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Content-Length", strconv.Itoa(len(data)))
	req.Header.Set("Authorization", auth)
	req.Header.Set("x-cos-security-token", str(cred["token"]))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("COS 上传失败 HTTP %d: %s", resp.StatusCode, string(body[:minLen(len(body), 200)]))
	}
	return nil
}

// ---------- 工具函数 ----------
func str(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func num(v interface{}) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return 0
}
func min(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}
