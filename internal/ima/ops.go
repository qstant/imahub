package ima

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ============ imahub 全功能扩展：列库/检索/拉原文/网页导入/移动/笔记 ============
// 所有方法复用 Client.api（已含 403/429 自适应退避、凭证注入）。

// KbInfo 知识库信息。
type KbInfo struct {
	KbID       string
	Name       string
	Role       string
	ContentCnt string
}

// ListLibs 列出全部知识库（自建可写 + 订阅只读），翻页全量。
func (c *Client) ListLibs() ([]KbInfo, error) {
	out := []KbInfo{}
	cursor := ""
	for page := 0; page < 20; page++ {
		data, err := c.api("openapi/wiki/v1/search_knowledge_base", map[string]interface{}{
			"query": "", "query_user": true, "cursor": cursor, "limit": 20,
		})
		if err != nil {
			return nil, err
		}
		if list, ok := data["info_list"].([]interface{}); ok {
			for _, raw := range list {
				m, _ := raw.(map[string]interface{})
				out = append(out, KbInfo{
					KbID: str(m["kb_id"]), Name: str(m["kb_name"]),
					Role: str(m["role_type"]), ContentCnt: fmt.Sprintf("%v", m["content_count"]),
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

// Tree 递归列出库文件树。返回前缀缩进行。
func (c *Client) Tree(kbID string) ([]string, error) {
	lines := []string{}
	var walk func(fid string, depth int) error
	walk = func(fid string, depth int) error {
		cursor := ""
		for {
			body := map[string]interface{}{
				"knowledge_base_id": kbID, "cursor": cursor, "limit": 50,
			}
			if fid != "" {
				body["folder_id"] = fid
			}
			data, err := c.api("openapi/wiki/v1/get_knowledge_list", body)
			if err != nil {
				return err
			}
			if list, ok := data["knowledge_list"].([]interface{}); ok {
				for _, raw := range list {
					m, _ := raw.(map[string]interface{})
					title := str(m["title"])
					mt := int(num(m["media_type"]))
					pad := strings.Repeat("  ", depth)
					if mt == 99 {
						lines = append(lines, pad+"[目录] "+title+"/")
						if err := walk(str(m["media_id"]), depth+1); err != nil {
							return err
						}
					} else {
						lines = append(lines, fmt.Sprintf("%s- %s  [%s]  mid=%s", pad, title, mediaTypeName(mt), str(m["media_id"])))
					}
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
		return nil
	}
	if err := walk("", 0); err != nil {
		return nil, err
	}
	return lines, nil
}

// SearchHit 检索命中。
type SearchHit struct {
	Title    string
	MediaID  string
	Type     int
	Summary  string
}

// SearchKnowledge 全文检索（单页，接口无翻页字段）。
func (c *Client) SearchKnowledge(kbID, query string, limit int) ([]SearchHit, error) {
	data, err := c.api("openapi/wiki/v1/search_knowledge", map[string]interface{}{
		"knowledge_base_id": kbID, "query": query, "cursor": "", "limit": limit,
	})
	if err != nil {
		return nil, err
	}
	out := []SearchHit{}
	if list, ok := data["info_list"].([]interface{}); ok {
		for _, raw := range list {
			m, _ := raw.(map[string]interface{})
			sm := str(m["highlight_content"])
			if sm == "" {
				sm = str(m["summary"])
			}
			if sm == "" {
				sm = str(m["answer"])
			}
			if sm == "" {
				sm = "（命中标题，无摘要）"
			}
			out = append(out, SearchHit{
				Title: str(m["title"]), MediaID: str(m["media_id"]),
				Type: int(num(m["media_type"])), Summary: strings.ReplaceAll(sm, "\n", " "),
			})
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// PullResult 拉原文结果。
type PullResult struct {
	Type     int
	Content  []byte
	Ext      string
	IsNote   bool
	NoteID   string
	FileName string
}

var mtExt = map[int]string{1: "pdf", 3: "doc", 4: "ppt", 5: "xls", 6: "html", 7: "md", 9: "png", 10: "png", 13: "txt", 14: "xmind", 20: "html", 21: "epub", 16: "html"}

// GetMediaInfo 拉取文件原文（get_media_info 拿下载链接 → 下载）。
func (c *Client) GetMediaInfo(mediaID string) (*PullResult, error) {
	data, err := c.api("openapi/wiki/v1/get_media_info", map[string]interface{}{"media_id": mediaID})
	if err != nil {
		return nil, err
	}
	mt := int(num(data["media_type"]))
	if mt == 11 {
		nb := ""
		if ext, ok := data["notebook_ext_info"].(map[string]interface{}); ok {
			nb = str(ext["notebook_id"])
		}
		return &PullResult{Type: mt, IsNote: true, NoteID: nb}, nil
	}
	ui, _ := data["url_info"].(map[string]interface{})
	url := str(ui["url"])
	if url == "" {
		return &PullResult{Type: mt, FileName: ""}, nil
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if hs, ok := ui["headers"].(map[string]interface{}); ok {
		for k, v := range hs {
			req.Header.Set(k, fmt.Sprintf("%v", v))
		}
	}
	resp, err := (&http.Client{Timeout: 90 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	ext := mtExt[mt]
	if ext == "" {
		ext = "bin"
	}
	return &PullResult{Type: mt, Content: content, Ext: ext, FileName: tail(mediaID, 12) + "." + ext}, nil
}

// ImportURLs 网页/公众号导入（≤10/次）。
func (c *Client) ImportURLs(kbID string, urls []string) error {
	if len(urls) > 10 {
		return fmt.Errorf("单次最多 10 个 URL")
	}
	_, err := c.api("openapi/wiki/v1/import_urls", map[string]interface{}{
		"knowledge_base_id": kbID, "urls": urls,
	})
	return err
}

// MoveKnowledge 批量移动文件到文件夹（同库，≤10/批）。
// MoveKnowledge 移动知识到目标夹。
// FIX v2.1.2 (P0): 返回落位状态字符串，move API成功后回读确认是否真落到目标夹。
//   - "ok"      : 回读确认所有 media_id 已在 dstFolderID 下
//   - "pending" : API成功但回读未确认（服务端索引延迟），需稍后 imatree 复核
// err 非 nil 表示 API 本身失败。绝不再静默返回"OK"制造假阳性。
func (c *Client) MoveKnowledge(kbID, dstFolderID string, mediaIDs []string) (string, error) {
	if len(mediaIDs) > 10 {
		return "", fmt.Errorf("单次最多 10 个 media_id")
	}
	infos := []interface{}{}
	for _, m := range mediaIDs {
		infos = append(infos, map[string]interface{}{"media_id": m})
	}
	if _, err := c.api("openapi/wiki/v1/move_knowledge", map[string]interface{}{
		"src_knowledge_base_id": kbID, "dst_knowledge_base_id": kbID,
		"dst_folder_id": dstFolderID, "infos": infos,
	}); err != nil {
		return "", err
	}
	// 回读确认：查目标夹子项，统计命中的 media_id
	children, rerr := c.ListChildren(dstFolderID)
	if rerr != nil {
		return "pending", nil // API成功但无法回读（403等），提示复核，不硬失败
	}
	got := map[string]bool{}
	for _, it := range children { got[it.MediaID] = true }
	landed := 0
	for _, m := range mediaIDs { if got[m] { landed++ } }
	if landed == len(mediaIDs) { return "ok", nil }
	return "pending", nil
}

// ============ Notes 模块 ============

type NoteBook struct {
	Name     string
	FolderID string
	NoteNum  string
}

func (c *Client) ListNotebooks() ([]NoteBook, error) {
	data, err := c.api("openapi/note/v1/list_notebook", map[string]interface{}{"cursor": "0", "limit": 20})
	if err != nil {
		return nil, err
	}
	out := []NoteBook{}
	if list, ok := data["note_folder_infos"].([]interface{}); ok {
		for _, raw := range list {
			m, _ := raw.(map[string]interface{})
			out = append(out, NoteBook{
				Name: str(m["name"]), FolderID: str(m["folder_id"]),
				NoteNum: fmt.Sprintf("%v", m["note_number"]),
			})
		}
	}
	return out, nil
}

type NoteItem struct {
	Title   string
	NoteID  string
	Summary string
}

func (c *Client) ListNotes(folderID string, n int) ([]NoteItem, error) {
	out := []NoteItem{}
	cursor := ""
	for len(out) < n {
		body := map[string]interface{}{
			"folder_id": folderID, "sort_type": 0, "cursor": cursor, "limit": minInt(20, n-len(out)),
		}
		data, err := c.api("openapi/note/v1/list_note", body)
		if err != nil {
			return nil, err
		}
		if list, ok := data["note_book_list"].([]interface{}); ok {
			for _, raw := range list {
				m, _ := raw.(map[string]interface{})
				sm := str(m["summary"])
				if len([]rune(sm)) > 40 {
					sm = string([]rune(sm)[:40])
				}
				out = append(out, NoteItem{Title: str(m["title"]), NoteID: str(m["note_id"]), Summary: sm})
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
	if len(out) > n {
		out = out[:n]
	}
	return out, nil
}

func (c *Client) SearchNotes(query string, byContent bool) ([]NoteItem, error) {
	qi := map[string]interface{}{"title": query}
	if byContent {
		qi = map[string]interface{}{"content": query}
	}
	data, err := c.api("openapi/note/v1/search_note", map[string]interface{}{
		"search_type": map[bool]int{false: 0, true: 1}[byContent],
		"query_info": qi, "start": 0, "end": 10,
	})
	if err != nil {
		return nil, err
	}
	out := []NoteItem{}
	if list, ok := data["search_note_infos"].([]interface{}); ok {
		for _, raw := range list {
			m, _ := raw.(map[string]interface{})
			info, _ := m["note_book_info"].(map[string]interface{})
			title := str(m["note_title"])
			if title == "" {
				title = str(m["title"])
			}
			if title == "" && info != nil {
				title = str(info["title"])
			}
			noteID := ""
			if info != nil {
				noteID = str(info["note_id"])
			}
			if noteID == "" {
				noteID = str(m["note_id"])
			}
			out = append(out, NoteItem{Title: title, NoteID: noteID})
		}
	}
	return out, nil
}

func (c *Client) ReadNote(noteID string) (string, error) {
	data, err := c.api("openapi/note/v1/get_doc_content", map[string]interface{}{
		"note_id": noteID, "target_content_format": 0,
	})
	if err != nil {
		return "", err
	}
	return str(data["content"]), nil
}

func (c *Client) NewNote(title, content string) (string, error) {
	return c.NewNoteIn(title, content, "")
}

// NewNoteIn 新建笔记并可归入指定笔记本（folder_id）。官方文档 import_doc 支持可选 folder_id。
func (c *Client) NewNoteIn(title, content, folderID string) (string, error) {
	full := "# " + title + "\n\n" + content
	if title == "" {
		full = content
	}
	body := map[string]interface{}{
		"content_format": 1, "content": full,
	}
	if folderID != "" {
		body["folder_id"] = folderID
	}
	data, err := c.api("openapi/note/v1/import_doc", body)
	if err != nil {
		return "", err
	}
	return str(data["note_id"]), nil
}

func (c *Client) AppendNote(noteID, content string) error {
	_, err := c.api("openapi/note/v1/append_doc", map[string]interface{}{
		"note_id": noteID, "content_format": 1, "content": "\n\n" + content,
	})
	return err
}

// ============ 辅助 ============

func mediaTypeName(mt int) string {
	names := map[int]string{1: "PDF", 2: "网页", 3: "Word", 4: "PPT", 5: "Excel", 6: "网页", 7: "Markdown", 9: "图片", 11: "笔记", 12: "QA", 13: "TXT", 14: "Xmind", 15: "录音", 16: "网页视频", 17: "对话", 18: "视频", 20: "HTML", 21: "EPUB", 99: "文件夹"}
	if n, ok := names[mt]; ok {
		return n
	}
	return fmt.Sprintf("%d", mt)
}

func tail(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[len(r)-n:])
	}
	return s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ReadFileArg 读 @文件 或直接返回文本。
func ReadFileArg(arg string) (string, error) {
	if strings.HasPrefix(arg, "@") {
		b, err := os.ReadFile(arg[1:])
		return string(b), err
	}
	return arg, nil
}

// DownloadDir 确保下载目录存在。
func DownloadDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return "", err
	}
	return abs, nil
}
