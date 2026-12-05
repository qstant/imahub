package main

import (
	"fmt"
	"sort"
	"strings"

	"imahub/internal/ima"
)

// findResult 一条增强检索结果：在 SearchHit 基础上补正文片段与本地打分。
type findResult struct {
	hit     ima.SearchHit
	snippet string // 正文首段（清洗后）
	score   int    // 本地相关度打分
}

// queryTokens 把查询串切成词元：按空白/常见分隔符切，中文单字与连续词都保留。
func queryTokens(q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	// 先按分隔符切
	fields := strings.FieldsFunc(q, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == '，' || r == '、' || r == '/' || r == '|' || r == ';' || r == '；'
	})
	var toks []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if len(s) >= 1 && !seen[s] {
			seen[s] = true
			toks = append(toks, s)
		}
	}
	for _, f := range fields {
		add(f)
		// 纯中文/长词额外按 2-gram 补，提升召回
		rs := []rune(f)
		if len(rs) >= 4 {
			for i := 0; i+2 <= len(rs); i++ {
				add(string(rs[i : i+2]))
			}
		}
	}
	return toks
}

// countHits 统计词元在文本中的命中次数（大小写不敏感）。
func countHits(text string, toks []string) int {
	text = strings.ToLower(text)
	n := 0
	for _, t := range toks {
		if t == "" {
			continue
		}
		n += strings.Count(text, t)
	}
	return n
}

// cleanSnippet 把正文清洗成可读首段：去 markdown 标记、压空白、截断。
func cleanSnippet(content []byte, n int) string {
	s := strings.ReplaceAll(string(content), "\r", "")
	lines := strings.Split(s, "\n")
	var kept []string
	for _, L := range lines {
		L = strings.TrimSpace(L)
		if L == "" {
			continue
		}
		// 跳过纯 markdown 装饰行
		if strings.Trim(L, "#*-_> ") == "" {
			continue
		}
		kept = append(kept, L)
		if len(strings.Join(kept, " ")) > n*3 {
			break
		}
	}
	joined := strings.Join(kept, " ")
	// 去掉常见 markdown 符号
	joined = strings.NewReplacer("**", "", "`", "", "```", "", "##", "", "# ", "").Replace(joined)
	return trunc(joined, n)
}

// opFind 增强检索：搜索 → 拉正文首段 → 本地打分 → 输出标题+摘要+正文片段。
func opFind(args []string) {
	if len(args) < 2 {
		fmt.Println("用法: imahub find <kb_id|@default> <关键词> [条数]")
		fmt.Println("示例: imahub find @default \"知识库 整理\" 8")
		return
	}
	kb := args[0]
	if kb == "@default" || kb == "-" {
		kb = opsKB("")
	}
	q := args[1]
	limit := 8
	if len(args) > 2 {
		fmt.Sscanf(args[2], "%d", &limit)
	}
	if limit < 1 {
		limit = 8
	}
	c, _, err := opsClient()
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	// 首次搜索取更多候选，供本地打分重排
	searchN := limit * 3
	if searchN < 20 {
		searchN = 20
	}
	hits, err := c.SearchKnowledge(kb, q, searchN)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	if len(hits) == 0 {
		fmt.Printf("检索「%s」无命中。提示：可换关键词，或确认该库是否为笔记库（用 nsou 搜笔记）。\n", q)
		return
	}
	toks := queryTokens(q)
	results := make([]findResult, 0, len(hits))
	for _, h := range hits {
		fr := findResult{hit: h}
		// 打分：标题命中权重 3，摘要命中权重 2
		fr.score = countHits(h.Title, toks)*3 + countHits(h.Summary, toks)*2
		// 拉正文首段（笔记走 GetMediaInfo 会返回 IsNote，跳过正文）
		r, e := c.GetMediaInfo(h.MediaID)
		if e == nil && r != nil && len(r.Content) > 0 && !r.IsNote {
			fr.snippet = cleanSnippet(r.Content, 160)
			fr.score += countHits(fr.snippet, toks) // 正文命中权重 1
		}
		results = append(results, fr)
	}
	// 按打分降序（稳定：同分保持原检索顺序）
	sort.SliceStable(results, func(i, j int) bool { return results[i].score > results[j].score })
	if len(results) > limit {
		results = results[:limit]
	}
	fmt.Printf("【find 增强检索】关键词=%s 库=%s 命中=%d 条（按相关度排序）\n", q, kb, len(results))
	for i, r := range results {
		fmt.Println(strings.Repeat("─", 50))
		fmt.Printf("%d. [%s] %s  (相关度 %d)\n", i+1, mediaName(r.hit.Type), r.hit.Title, r.score)
		fmt.Printf("   media_id = %s\n", r.hit.MediaID)
		if r.hit.Summary != "" && r.hit.Summary != "（命中标题，无摘要）" {
			fmt.Printf("   摘要: %s\n", trunc(r.hit.Summary, 120))
		}
		if r.snippet != "" {
			fmt.Printf("   正文: %s\n", r.snippet)
		} else if r.hit.Type == 11 {
			fmt.Printf("   正文: （笔记，用 imahub read <note_id> 读取；或 imahub note <media_id>）\n")
		} else {
			fmt.Printf("   正文: （该条目无可读正文片段，用 imahub qu <media_id> 拉取）\n")
		}
	}
	fmt.Println("\n提示：正文为公开接口可拉取的首段（非大模型语义摘要）；拉取全文用 imahub qu <media_id>。")
}
