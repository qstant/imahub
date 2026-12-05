package ima

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// UploadOptions 上传选项。
type UploadOptions struct {
	LocalDirs     []string
	PerDirFolder  bool // 每个目录用其目录名作库内子目录
	DryRun        bool
	Batch         int
	NoScan        bool
	StateDir      string
	ExcludeDirs   []string
	ExcludeFiles  []string
	StopCh       <-chan struct{} // daemon 优雅停止信号（nil 不检查）
}

// maxFolderDepth 是 IMA 知识库允许的文件夹最大层级（实测 8，第 9 层返回 code=220001 层级上限）。
const maxFolderDepth = 8

// UploadResult 统计。
type UploadResult struct {
	Sent, Skipped, Failed, Blocked, Excluded int
}

// ScanFile 是待上传文件。
type ScanFile struct {
	Abs  string
	Rel  string
}

// inList 判断字符串是否在列表（精确）。
func inList(s string, list []string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}

// ScanDir 扫描单个目录，返回支持格式文件 + 排除计数。
func ScanDir(localDir string, opt UploadOptions) ([]ScanFile, int) {
	out := []ScanFile{}
	excluded := 0
	absRoot, err := filepath.Abs(localDir)
	if err != nil {
		return out, 0
	}
	filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || inList(name, opt.ExcludeDirs) {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if inList(name, opt.ExcludeFiles) {
			excluded++
			return nil
		}
		if _, _, _, ok := Kind(path); !ok {
			excluded++
			return nil
		}
		rel, _ := filepath.Rel(absRoot, path)
		out = append(out, ScanFile{Abs: path, Rel: filepath.ToSlash(rel)})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, excluded
}

// sensitivePatterns 是上传前密钥自检（承营云模板）。
var sensitivePatterns = []struct {
	pat  string
	desc string
}{
	{`(?s)sk-[A-Za-z0-9]{16,}`, "sk- 前缀 API Key"},
	{`-----BEGIN [A-Z ]*PRIVATE KEY-----`, "私钥块"},
	{`(?i)(api[_-]?key|apikey|secret|token|password|client[_-]?id)[ \t]*[:=][ \t]*['\"]?[A-Za-z0-9+/]{24,}`, "疑似凭据赋值"},
	{`a56c1fe2[0-9a-f]{8,}`, "GLM 风格密钥前缀"},
}

// SecurityScan 返回 (ok, 命中说明)。
func SecurityScan(path string) (bool, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, "读取失败"
	}
	s := string(data)
	// 简化正则：用 strings 判断关键特征
	if idx := strings.Index(s, "-----BEGIN "); idx >= 0 && strings.Contains(s[idx:], "PRIVATE KEY-----") {
		return false, "私钥块"
	}
	for _, p := range sensitivePatterns {
		if p.desc == "sk- 前缀 API Key" {
			if hasSKKey(s) {
				return false, p.desc
			}
		}
		if p.desc == "疑似凭据赋值" && hasCredentialAssign(s) {
			return false, p.desc
		}
		if p.desc == "GLM 风格密钥前缀" && strings.Contains(s, "a56c1fe2") {
			return false, p.desc
		}
	}
	return true, ""
}

func hasSKKey(s string) bool {
	i := 0
	for {
		p := strings.Index(s[i:], "sk-")
		if p < 0 {
			return false
		}
		j := i + p + 3
		n := 0
		for j < len(s) && ((s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= '0' && s[j] <= '9')) {
			n++
			j++
		}
		if n >= 16 {
			return true
		}
		i = i + p + 3
	}
}
func hasCredentialAssign(s string) bool {
	keys := []string{"api_key", "apikey", "api-key", "client_id", "clientid", "secret", "token", "password"}
	low := strings.ToLower(s)
	for _, k := range keys {
		p := 0
		for {
			i := strings.Index(low[p:], k)
			if i < 0 {
				break
			}
			rest := low[p+i+len(k):]
			// 跳过若干空白后应为 : 或 =
			j := 0
			for j < len(rest) && (rest[j] == ' ' || rest[j] == '\t') {
				j++
			}
			if j < len(rest) && (rest[j] == ':' || rest[j] == '=') {
				// 值长度 >=24
				v := rest[j+1:]
				vv := strings.TrimLeft(v, " \t'\"")
				cnt := 0
				for cnt < len(vv) && ((vv[cnt] >= 'a' && vv[cnt] <= 'z') || (vv[cnt] >= 'A' && vv[cnt] <= 'Z') ||
					(vv[cnt] >= '0' && vv[cnt] <= '9') || vv[cnt] == '+' || vv[cnt] == '/' || vv[cnt] == '=') {
					cnt++
				}
				if cnt >= 24 {
					return true
				}
			}
			p = p + i + len(k)
		}
	}
	return false
}

// stateFile 根据 kb/folder/localDir 生成状态文件路径。
func stateFile(stateDir, kbID, folder, localDir string) string {
	h := sha1.Sum([]byte(kbID + "|" + folder + "|" + localDir))
	tag := hex.EncodeToString(h[:])[:12]
	os.MkdirAll(stateDir, 0755)
	return filepath.Join(stateDir, "upload_"+tag+".txt")
}

func loadState(path string) map[string]bool {
	m := map[string]bool{}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			m[s] = true
		}
	}
	return m
}
func saveState(path string, m map[string]bool) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	tmp := path + ".tmp"
	f, _ := os.Create(tmp)
	for _, k := range keys {
		fmt.Fprintln(f, k)
	}
	f.Close()
	os.Rename(tmp, path)
}

// rebuildState 从知识库重建已上传清单。
func (c *Client) rebuildState(folder string) map[string]bool {
	got := map[string]bool{}
	root, err := c.ResolveFolder(folder)
	if err != nil {
		return got
	}
	var walk func(fid, prefix string)
	walk = func(fid, prefix string) {
		items, err := c.ListChildren(fid)
		if err != nil {
			return
		}
		for _, it := range items {
			if it.MediaType == 99 {
				walk(it.MediaID, prefix+it.Title+"/")
			} else {
				got[prefix+it.Title] = true
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	walk(root, "")
	return got
}

// UploadDir 上传单个目录，返回统计。
func (c *Client) UploadDir(opt UploadOptions, localDir, folder string) (UploadResult, error) {
	res := UploadResult{}
	files, excluded := ScanDir(localDir, opt)
	res.Excluded = excluded
	absRoot, _ := filepath.Abs(localDir)
	sp := stateFile(opt.StateDir, c.KBID, folder, absRoot)
	synced := loadState(sp)
	if synced == nil && !opt.DryRun {
		synced = c.rebuildState(folder)
		fmt.Printf("[state] 从库重建 %d 条\n", len(synced))
	}
	if synced == nil {
		synced = map[string]bool{}
	}
	fmt.Printf("[plan] %s → 库%s/%s · 支持格式 %d · 排除 %d · 已同步 %d\n",
		filepath.Base(localDir), c.KBID[:minS(len(c.KBID), 12)], folder, len(files), excluded, len(synced))
	if opt.DryRun {
		for i, f := range files {
			if i >= 40 {
				break
			}
			mark := "待传"
			if synced[f.Rel] {
				mark = "已传"
			}
			fmt.Printf("  [%s] %s\n", mark, f.Rel)
		}
		n := 0
		for _, f := range files {
			if !synced[f.Rel] {
				n++
			}
		}
		fmt.Printf("[dry-run] 待传 %d 个，未实际上传\n", n)
		return res, nil
	}
	folderCache := map[string]string{}
	if opt.StopCh != nil {
		select {
		case <-opt.StopCh:
			fmt.Printf("[stop] 收到停止信号，本轮停止（已存的已落盘，重跑续传）\n")
			return res, nil
		default:
		}
	}
	for _, f := range files {
		if synced[f.Rel] {
			res.Skipped++
			continue
		}
		if !opt.NoScan {
			if ok, why := SecurityScan(f.Abs); !ok {
				res.Blocked++
				fmt.Printf("BLOCK %s <- %s\n", f.Rel, why)
				continue
			}
		}
		rd := filepath.ToSlash(filepath.Dir(f.Rel))
		if rd == "." {
			rd = ""
		}
		fullFolder := folder
		if rd != "" {
			fullFolder = folder + "/" + rd
		}
		// IMA 层级上限保护：超过 maxFolderDepth 时截断到上限层，
		// 把超出层级用文件名前缀标记，保证文件不丢、层级信息不丢。
		uploadName := ""
		parts := strings.Split(fullFolder, "/")
		depth := 0
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				depth++
			}
		}
		if depth > maxFolderDepth {
			kept := parts[:maxFolderDepth]
			fullFolder = strings.Join(kept, "/")
			extra := parts[maxFolderDepth:]
			prefix := "L" + strings.Join(extra, "-L") + "_"
			ext := filepath.Ext(f.Rel)
			uploadName = prefix + strings.TrimSuffix(filepath.Base(f.Rel), ext) + ext
			fmt.Printf("DEPTH %s -> 层级上限%d，降级到 %s，文件名标记 %s\n", f.Rel, maxFolderDepth, fullFolder, uploadName)
		}
		fid, ok := folderCache[fullFolder]
		if !ok {
			var err error
			fid, err = c.ResolveFolder(fullFolder)
			if err != nil {
				res.Failed++
				fmt.Printf("FAIL %s <- 目录创建失败 %v\n", f.Rel, err)
				continue
			}
			folderCache[fullFolder] = fid
		}
		c.Limiter.Wait()
		c.lastRateLimited = false
		newName, err := c.UploadOneAs(f.Abs, fid, uploadName)
		if err != nil {
			res.Failed++
		limited := c.lastRateLimited || strings.Contains(err.Error(), "429") ||
			strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "HTTP 5")
		c.Limiter.OnFailure(limited)

			fmt.Printf("FAIL %s <- %v\n", f.Rel, err)
		} else {
			c.Limiter.OnSuccess()

			synced[f.Rel] = true
			saveState(sp, synced)
			res.Sent++
			note := ""
			base := filepath.Base(f.Rel)
			if newName != base {
				note = " (重名→" + newName + ")"
			}
			fmt.Printf("OK   %s%s\n", f.Rel, note)
		}
		if opt.Batch > 0 && res.Sent >= opt.Batch {
			fmt.Printf("[batch] 达上限 %d，退出；再跑续传\n", opt.Batch)
			break
		}
		if c.Throttle > 0 {
		// 间隔由 c.Limiter.Wait() 在下一文件前统一处理
		}
	}
	fmt.Printf("[done] %s sent=%d skipped=%d failed=%d blocked=%d excluded=%d total=%d\n",
		filepath.Base(localDir), res.Sent, res.Skipped, res.Failed, res.Blocked, res.Excluded, len(synced))
	return res, nil
}

func minS(a, b int) int {
	if a < b {
		return a
	}
	return b
}
