package main

import (
	"fmt"
	"os"
	"strings"

	"imahub/internal/config"
	"imahub/internal/ima"
)

// ============ imahub 全功能命令处理 ============
// 命令：libs tree sou qu up url dir mv note books notes nsou read new add

func opsClient() (*ima.Client, *config.Config, error) {
	cfg, err := config.Load("")
	if err != nil {
		return nil, nil, err
	}
	c := ima.New(cfg.KBID, cfg.ClientID, cfg.APIKey, cfg.KBFolder, cfg.ThrottleMS)
	return c, cfg, nil
}

// opsKB 返回 kbID：显式参数优先，否则环境变量，否则配置默认。
func opsKB(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := os.Getenv("IMACL_DEFAULT_KB"); v != "" {
		return v
	}
	if cfg, err := config.Load(""); err == nil {
		return cfg.KBID
	}
	return ""
}

func handleOps(cmd string, args []string) {
	switch cmd {
	case "libs", "库":
		opLibs()
	case "tree", "树":
		opTree(args)
	case "sou", "搜", "search":
		opSou(args)
	case "find", "增强检索", "找":
		opFind(args)
	case "qu", "取", "pull":
		opQu(args)
	case "url", "网页":
		opURL(args)
	case "dir", "建夹", "mkdir":
		opDir(args)
	case "mv", "移", "move":
		opMv(args)
	case "note", "笔":
		opNote(args)
	case "books", "本":
		opBooks()
	case "notes", "记":
		opNotes(args)
	case "nsou", "搜笔":
		opNsou(args)
	case "read", "读":
		opRead(args)
	case "new", "新建":
		opNew(args)
	case "add", "追加":
		opAdd(args)
	default:
		fmt.Println("未知命令:", cmd)
	}
}

func opLibs() {
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	libs, err := c.ListLibs()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	own, sub := 0, 0
	for _, l := range libs {
		if l.Role == "创建者" {
			own++
		} else {
			sub++
		}
	}
	fmt.Printf("共 %d 个知识库：自建可写 %d + 订阅只读 %d\n\n", len(libs), own, sub)
	fmt.Println("── 自建可写（可检索+拉取+上传） ──")
	i := 0
	for _, l := range libs {
		if l.Role == "创建者" {
			i++
			fmt.Printf("%2d. %-24s %s  (%s 件)\n", i, l.Name, l.KbID, l.ContentCnt)
		}
	}
	fmt.Println("── 订阅只读（可检索+拉取） ──")
	i = 0
	for _, l := range libs {
		if l.Role != "创建者" {
			i++
			fmt.Printf("%2d. %-24s %s  (%s 件)\n", i, l.Name, l.KbID, l.ContentCnt)
		}
	}
}

func opTree(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ima tree <kb_id>")
		return
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	lines, err := c.Tree(args[0])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	for _, l := range lines {
		fmt.Println(l)
	}
	fmt.Printf("\n共 %d 项\n", len(lines))
}

func opSou(args []string) {
	if len(args) < 2 {
		fmt.Println("用法: ima sou <kb_id|@default> <关键词> [条数]")
		return
	}
	kb := args[0]
	if kb == "@default" || kb == "-" {
		kb = opsKB("")
	}
	q := args[1]
	limit := 10
	if len(args) > 2 {
		fmt.Sscanf(args[2], "%d", &limit)
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	hits, err := c.SearchKnowledge(kb, q, limit)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	for _, h := range hits {
		fmt.Println(strings.Repeat("─", 50))
		fmt.Printf("[%s] %s\n", mediaName(h.Type), h.Title)
		fmt.Printf("  media_id = %s\n", h.MediaID)
		fmt.Printf("  摘要: %s\n", trunc(h.Summary, 120))
	}
	fmt.Printf("\n共 %d 条。拉取原文: ima qu <media_id>\n", len(hits))
}

func opQu(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ima qu <media_id> [保存目录]")
		return
	}
	mid := args[0]
	dir := "./ima_downloads"
	if len(args) > 1 {
		dir = args[1]
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	r, err := c.GetMediaInfo(mid)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	if r.IsNote {
		fmt.Printf("这是「笔记」(notebook_id=%s)，读原文用: ima note <media_id>\n", r.NoteID)
		return
	}
	if len(r.Content) == 0 {
		fmt.Println("无下载链接（仅 ima 客户端可见）")
		return
	}
	abs, err := ima.DownloadDir(dir)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	path := abs + string(os.PathSeparator) + r.FileName
	if err := os.WriteFile(path, r.Content, 0644); err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("已拉取 [%s] %d 字节 → %s\n", mediaName(r.Type), len(r.Content), path)
}

func opURL(args []string) {
	if len(args) < 2 {
		fmt.Println("用法: ima url <kb_id|@default> <URL> [URL...]  (≤10/次)")
		return
	}
	kb := args[0]
	if kb == "@default" || kb == "-" {
		kb = opsKB("")
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	if err := c.ImportURLs(kb, args[1:]); err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("已导入 %d 个网页 → %s\n", len(args)-1, kb)
}

func opDir(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ima dir <a/b/c>  (按默认库，可用 IMA_KB_ID 覆盖)")
		return
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fid, err := c.ResolveFolder(args[0])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("文件夹就绪: %s  (folder_id=%s)\n", args[0], fid)
}

func opMv(args []string) {
	// 用法: ima mv <folder_id> <media_id...>  （最后一个参数是目标夹？这里用第一参数作目标夹）
	if len(args) < 2 {
		fmt.Println("用法: ima mv <目标folder_id> <media_id...>  (≤10/批)")
		return
	}
	folder := args[0]
	ids := args[1:]
	c, cfg, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	for i := 0; i < len(ids); i += 10 {
		end := i + 10
		if end > len(ids) {
			end = len(ids)
		}
		status, err := c.MoveKnowledge(cfg.KBID, folder, ids[i:end])
		if err != nil {
			fmt.Printf("批次 %d ERR %v\n", i/10, err)
			return
		}
		// FIX v2.1.2 (P0): 按真实落位状态打印，不再无条件 OK（消除假阳性）
		if status == "ok" {
			fmt.Printf("批次 %d 移动 %d 项 OK（已回读确认落位）\n", i/10, end-i)
		} else {
			fmt.Printf("批次 %d 移动 %d 项 已提交但未回读确认（目录索引可能有数分钟延迟，请稍后 imatree 复核）\n", i/10, end-i)
		}
}
}

func opNote(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ima note <media_id>  (KB 内笔记类原文)")
		return
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	r, err := c.GetMediaInfo(args[0])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	nb := r.NoteID
	if nb == "" && len(r.Content) > 0 {
		fmt.Println(string(r.Content))
		return
	}
	txt, err := c.ReadNote(nb)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Println(txt)
}

func opBooks() {
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	books, err := c.ListNotebooks()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	for _, b := range books {
		fmt.Printf("· %s  folder_id=%s  (%s篇)\n", b.Name, b.FolderID, b.NoteNum)
	}
	fmt.Printf("共 %d 本\n", len(books))
}

func opNotes(args []string) {
	folder := ""
	n := 20
	if len(args) > 0 {
		folder = args[0]
	}
	if len(args) > 1 {
		fmt.Sscanf(args[1], "%d", &n)
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	items, err := c.ListNotes(folder, n)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	for _, it := range items {
		fmt.Printf("· %s  note_id=%s  %s\n", trunc(it.Title, 36), it.NoteID, it.Summary)
	}
	fmt.Printf("共 %d 条\n", len(items))
}

func opNsou(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ima nsou <词> [--content]")
		return
	}
	byContent := false
	for _, a := range args[1:] {
		if a == "--content" {
			byContent = true
		}
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	items, err := c.SearchNotes(args[0], byContent)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	for _, it := range items {
		fmt.Printf("· %s  note_id=%s\n", it.Title, it.NoteID)
	}
	fmt.Printf("共 %d 条\n", len(items))
}

func opRead(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ima read <note_id>")
		return
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	txt, err := c.ReadNote(args[0])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Println(txt)
}

func opNew(args []string) {
	if len(args) < 2 {
		fmt.Println("用法: ima new <标题> <内容|@文件>")
		return
	}
	content, err := ima.ReadFileArg(args[1])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	folderID := ""
	if len(args) > 2 {
		folderID = args[2]
	}
	nid, err := c.NewNoteIn(args[0], content, folderID)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	if folderID != "" {
		fmt.Printf("新建笔记 note_id=%s → 归入笔记本 %s\n", nid, folderID)
	} else {
		fmt.Printf("新建笔记 note_id=%s\n", nid)
	}
}

func opAdd(args []string) {
	if len(args) < 2 {
		fmt.Println("用法: ima add <note_id> <内容|@文件>")
		return
	}
	content, err := ima.ReadFileArg(args[1])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	if err := c.AppendNote(args[0], content); err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("已追加到 %s\n", args[0])
}

func mediaName(t int) string {
	names := map[int]string{1: "PDF", 3: "Word", 4: "PPT", 5: "Excel", 7: "Markdown", 9: "图片", 11: "笔记", 13: "TXT", 14: "Xmind", 20: "HTML", 21: "EPUB"}
	if n, ok := names[t]; ok {
		return n
	}
	return fmt.Sprintf("%d", t)
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
