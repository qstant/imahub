// Package mcpserver 实现标准 MCP（Model Context Protocol）stdio server，
// 把 imahub 的能力暴露为可被 AI 助手「发现、查看用法、调用」的工具与资源。
package mcpserver

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Tool 是 MCP 工具定义（含 JSON Schema，AI 据此了解用法）。
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// Resource 是 MCP 资源定义（可被 AI 读取的静态/动态资料）。
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType"`
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *rpcError   `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// serverInfo 由上层注入（版本号），避免循环依赖。
var version string

func SetVersion(v string) { version = v }

func schema(props map[string]interface{}, required ...string) map[string]interface{} {
	if required == nil {
		required = []string{}
	}
	return map[string]interface{}{
		"type": "object", "properties": props, "required": required,
	}
}

// tools 是 imahub 暴露给 MCP 客户端的全部工具。描述里写清用法，AI 一看就懂。
func tools(exe string) []Tool {
	return []Tool{
		{"imahub_help", "查看 imahub 全部命令或某个命令的详解。不确定怎么用时先调它。参数 command 传命令名（如 upload/convert/scan/config/daemon/formats），留空看总览。", schema(map[string]interface{}{
			"command": map[string]interface{}{"type": "string", "description": "命令名，留空看总览"},
		}),
		},
		{"imahub_version", "查看 imahub 工具版本与支持的平台。无需参数。", schema(map[string]interface{}{})},
		{"imahub_formats", "列出 IMA 知识库支持的全部文件格式与单文件上限。无需参数。", schema(map[string]interface{}{})},
		{"imahub_config", "查看/管理个人配置。action: show 显示当前配置(凭证脱敏)/path 显示配置路径/init 生成模板。注意 kb_id、api_key 是每人每库不同的私有凭证。", schema(map[string]interface{}{
			"action": map[string]interface{}{"type": "string", "enum": []string{"show", "path", "init"}, "description": "操作，默认 show"},
		}),
		},
		{"imahub_scan", "上传前安全体检：扫描目录内支持格式的文件，列出含疑似密钥、会被上传自检拒传的文件。", schema(map[string]interface{}{
			"path": map[string]interface{}{"type": "string", "description": "要体检的目录绝对路径"},
		}, "path"),
		},
		{"imahub_upload", "上传目录到 IMA 知识库（按原目录层级镜像，可断点续传）。正式上传前建议先 dry_run=true 看清单。注意：需要使用者自己的配置已填好 kb_id/api_key。", schema(map[string]interface{}{
			"path":      map[string]interface{}{"type": "string", "description": "要上传的目录绝对路径"},
			"dry_run":   map[string]interface{}{"type": "boolean", "description": "只列清单不上传，默认 false"},
			"batch":     map[string]interface{}{"type": "integer", "description": "本轮最多传 N 个，0 表示不限"},
			"kb_folder": map[string]interface{}{"type": "string", "description": "库内一级目录（覆盖配置）"},
			"per_dir":   map[string]interface{}{"type": "boolean", "description": "每个一级子目录用目录名作库内目录"},
			"no_scan":   map[string]interface{}{"type": "boolean", "description": "跳过密钥自检（不建议）"},
		}, "path"),
		},
		{"imahub_convert", "把源码目录逐文件转成 .md 镜像（层级完全对齐，每目录生成 INDEX.md 导航）。代码类文件 IMA 不直接接受，先转镜像再上传。", schema(map[string]interface{}{
			"src":          map[string]interface{}{"type": "string", "description": "源目录绝对路径"},
			"dst":          map[string]interface{}{"type": "string", "description": "目标镜像目录绝对路径"},
			"exclude_dirs": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "排除的目录名，如 .git、node_modules"},
			"exclude_exts": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "排除的后缀，如 pyc、json"},
			"force":        map[string]interface{}{"type": "boolean", "description": "覆盖已存在镜像"},
		}, "src", "dst"),
		},
		{"imahub_daemon", "常驻后台上传服务：进程不停、持续扫描续传、自适应限速抗限流。action=start 用 nohup 后台启动并管理；stop/status/restart 管理已有服务。", schema(map[string]interface{}{
			"action":    map[string]interface{}{"type": "string", "enum": []string{"start", "stop", "status", "restart"}, "description": "操作，默认 status"},
			"path":      map[string]interface{}{"type": "string", "description": "要常驻上传的目录绝对路径（start 时用）"},
			"kb_folder": map[string]interface{}{"type": "string", "description": "库内一级目录（start 时用）"},
			"poll_ms":   map[string]interface{}{"type": "integer", "description": "每轮间等待毫秒（start 时用，默认 60000）"},
		}),
		},
		// imahub 全功能工具（ima 短名，无下划线减号，拼音/英文取短）
		{"imalib", "列出全部知识库与 KB_ID（自建可写+订阅只读）。无需参数。", schema(map[string]interface{}{})},
		{"imatree", "递归列出某知识库的文件树（文件夹自动下钻）。参数 kb_id。", schema(map[string]interface{}{
			"kb_id": map[string]interface{}{"type": "string", "description": "知识库 ID，如 ima_kb_xxx"},
		}, "kb_id"),
		},
		{"imasou", "知识库全文检索（标题+语义融合），返回命中标题与 media_id。参数 kb_id、query、limit(默认10)。", schema(map[string]interface{}{
			"kb_id": map[string]interface{}{"type": "string", "description": "知识库 ID"},
			"query": map[string]interface{}{"type": "string", "description": "检索关键词"},
			"limit": map[string]interface{}{"type": "integer", "description": "返回条数，默认10"},
		}, "kb_id", "query"),
		},
		{"imafind", "增强检索（搜索→拉正文首段→本地打分），返回标题+摘要+正文片段+media_id。参数 kb_id、query、limit(默认8)。", schema(map[string]interface{}{
			"kb_id": map[string]interface{}{"type": "string", "description": "知识库 ID，@default 用默认库"},
			"query": map[string]interface{}{"type": "string", "description": "检索关键词"},
			"limit": map[string]interface{}{"type": "integer", "description": "返回条数，默认8"},
		}, "kb_id", "query"),
		},
		{"imaqu", "根据 media_id 拉取文件原文到本地保存目录。参数 media_id、dir(默认 ./ima_downloads)。", schema(map[string]interface{}{
			"media_id": map[string]interface{}{"type": "string", "description": "文件 media_id"},
			"dir": map[string]interface{}{"type": "string", "description": "保存目录"},
		}, "media_id"),
		},
		{"imaurl", "网页/公众号 URL 导入知识库（单次≤10）。参数 kb_id、urls 数组。", schema(map[string]interface{}{
			"kb_id": map[string]interface{}{"type": "string", "description": "知识库 ID"},
			"urls": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "URL 列表"},
		}, "kb_id", "urls"),
		},
		{"imadir", "在知识库内幂等创建文件夹（支持 a/b/c 多级）。参数 path。", schema(map[string]interface{}{
			"path": map[string]interface{}{"type": "string", "description": "库内文件夹路径，如 a/b/c"},
		}, "path"),
		},
		{"imamv", "把文件批量移动到库内文件夹（单次≤10，KB无删除接口=用移动归档）。参数 folder_id、media_ids 数组。", schema(map[string]interface{}{
			"folder_id": map[string]interface{}{"type": "string", "description": "目标文件夹 media_id"},
			"media_ids": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "要移动的 media_id 列表"},
		}, "folder_id", "media_ids"),
		},
		{"imanote", "读取知识库内笔记类文件(media_type=11)的原文。参数 media_id。", schema(map[string]interface{}{
			"media_id": map[string]interface{}{"type": "string", "description": "笔记 media_id"},
		}, "media_id"),
		},
		{"imabooks", "列出全部笔记本（名称+folder_id+篇数）。无需参数。", schema(map[string]interface{}{})},
		{"imanotes", "列出笔记列表。参数 folder_id(可选,空=全部)、n(默认20)。", schema(map[string]interface{}{
			"folder_id": map[string]interface{}{"type": "string", "description": "笔记本 folder_id，空=全部"},
			"n": map[string]interface{}{"type": "integer", "description": "条数，默认20"},
		}),
		},
		{"imansou", "搜索笔记（默认按标题，content=true 按正文）。参数 query、content(可选)。", schema(map[string]interface{}{
			"query": map[string]interface{}{"type": "string", "description": "关键词"},
			"content": map[string]interface{}{"type": "boolean", "description": "true=按正文搜，默认按标题"},
		}, "query"),
		},
		{"imaread", "读取笔记正文（note_id 来自 imanotes/imansou）。参数 note_id。", schema(map[string]interface{}{
			"note_id": map[string]interface{}{"type": "string", "description": "笔记 ID"},
		}, "note_id"),
		},
		{"imanew", "新建笔记。参数 title、content（支持 @文件路径 读文件）。", schema(map[string]interface{}{
			"title": map[string]interface{}{"type": "string", "description": "笔记标题"},
			"content": map[string]interface{}{"type": "string", "description": "正文，或 @文件路径"},
		}, "title", "content"),
		},
		{"imaadd", "向已有笔记追加内容（敏感操作）。参数 note_id、content（支持 @文件路径）。", schema(map[string]interface{}{
			"note_id": map[string]interface{}{"type": "string", "description": "笔记 ID"},
			"content": map[string]interface{}{"type": "string", "description": "追加内容，或 @文件路径"},
		}, "note_id", "content"),
		},
		{"imahub_mcp_health", "MCP 服务自身健康检查：返回服务名、版本、工具数、资源数。无需参数。", schema(map[string]interface{}{})},
	}
}

func resources() []Resource {
	return []Resource{
		{"imahub://help", "imahub 完整帮助", "全部命令、用法、配置说明、安全机制", "text/plain"},
		{"imahub://formats", "IMA 支持格式", "支持的格式与单文件上限", "text/plain"},
		{"imahub://config", "配置说明", "kb_id/api_key 个人私有配置与查找顺序", "text/plain"},
		{"imahub://daemon", "常驻服务说明", "自适应限速与抗限流机制", "text/plain"},
	}
}

func strArg(args map[string]interface{}, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
func boolArg(args map[string]interface{}, key string) bool {
	if v, ok := args[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}
func intArg(args map[string]interface{}, key string) int {
	if v, ok := args[key]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return 0
}
func arrArg(args map[string]interface{}, key string) []string {
	out := []string{}
	if v, ok := args[key]; ok {
		if a, ok := v.([]interface{}); ok {
			for _, x := range a {
				if s, ok := x.(string); ok {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// runExe 调用 imahub 子命令，把 stdout+stderr 合并返回（超时 5 分钟）。
func runExe(exe string, argv ...string) string {
	cmd := exec.Command(exe, argv...)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return fmt.Sprintf("执行失败: %v", err)
	}
	return string(out)
}

// callTool 执行一个 MCP 工具调用，返回给 AI 的文本结果。
func callTool(exe, name string, args map[string]interface{}) (string, error) {
	switch name {
	case "imahub_help":
		if c := strArg(args, "command"); c != "" {
			return runExe(exe, "help", c), nil
		}
		return runExe(exe, "help"), nil
	case "imahub_version":
		return runExe(exe, "version"), nil
	case "imahub_formats":
		return runExe(exe, "formats"), nil
	case "imahub_config":
		a := strArg(args, "action")
		if a == "" {
			a = "show"
		}
		return runExe(exe, "config", a), nil
	case "imahub_scan":
		p := strArg(args, "path")
		if p == "" {
			return "", fmt.Errorf("path 必填")
		}
		return runExe(exe, "scan", p), nil
	case "imahub_upload":
		p := strArg(args, "path")
		if p == "" {
			return "", fmt.Errorf("path 必填")
		}
		argv := []string{p}
		if boolArg(args, "dry_run") {
			argv = append(argv, "--dry-run")
		}
		if n := intArg(args, "batch"); n > 0 {
			argv = append(argv, "--batch", fmt.Sprint(n))
		}
		if f := strArg(args, "kb_folder"); f != "" {
			argv = append(argv, "--kb-folder", f)
		}
		if boolArg(args, "per_dir") {
			argv = append(argv, "--per-dir")
		}
		if boolArg(args, "no_scan") {
			argv = append(argv, "--no-scan")
		}
		return runExe(exe, argv...), nil
	case "imahub_convert":
		src, dst := strArg(args, "src"), strArg(args, "dst")
		if src == "" || dst == "" {
			return "", fmt.Errorf("src 与 dst 必填")
		}
		argv := []string{"convert", src, dst}
		for _, d := range arrArg(args, "exclude_dirs") {
			argv = append(argv, "-d", d)
		}
		for _, e := range arrArg(args, "exclude_exts") {
			argv = append(argv, "-e", e)
		}
		if boolArg(args, "force") {
			argv = append(argv, "-f")
		}
		return runExe(exe, argv...), nil
	case "imahub_daemon":
		a := strArg(args, "action")
		if a == "" {
			a = "status"
		}
		// status 直接走 Go 内建 daemonStatus（标准 state_dir，不依赖旧 shell 脚本）
		if a == "status" {
			return runExe(exe, "daemon", "status"), nil
		}
		// 其余动作通过随附的 run_daemon.sh 管理（nohup 后台）
		script := filepath.Join(filepath.Dir(exe), "run_daemon.sh")
		if _, err := os.Stat(script); err != nil {
			script = "<toolchain>/ima上传工具/run_daemon.sh"
		}
		p := strArg(args, "path")
		kb := strArg(args, "kb_folder")
		argv := []string{script, p, kb, a}
		if n := intArg(args, "poll_ms"); n > 0 && a == "start" {
			// 轮询间隔通过环境变量透传（脚本内可用）
			cmd := exec.Command("bash", argv...)
			cmd.Env = append(os.Environ(), fmt.Sprintf("IMAHUB_POLL_MS=%d", n))
			out, err := cmd.CombinedOutput()
			if err != nil && len(out) == 0 {
				return "", err
			}
			return string(out), nil
		}
		return runExe("bash", argv...), nil
	case "imahub_mcp_health":
		return fmt.Sprintf("imahub MCP server OK\nversion=%s\ntools=%d\nresources=%d\nexe=%s",
			version, len(tools(exe)), len(resources()), exe), nil
	case "imalib":
		return runExe(exe, "libs"), nil
	case "imatree":
		return runExe(exe, "tree", strArg(args, "kb_id")), nil
	case "imasou":
		argv := []string{"sou", strArg(args, "kb_id"), strArg(args, "query")}
		if n := intArg(args, "limit"); n > 0 {
			argv = append(argv, fmt.Sprint(n))
		}
		return runExe(exe, argv...), nil
	case "imafind":
		argv := []string{"find", strArg(args, "kb_id"), strArg(args, "query")}
		if n := intArg(args, "limit"); n > 0 {
			argv = append(argv, fmt.Sprint(n))
		}
		return runExe(exe, argv...), nil
	case "imaqu":
		argv := []string{"qu", strArg(args, "media_id")}
		if d := strArg(args, "dir"); d != "" {
			argv = append(argv, d)
		}
		return runExe(exe, argv...), nil
	case "imaurl":
		argv := []string{"url", strArg(args, "kb_id")}
		urls := arrArg(args, "urls")
		if len(urls) == 0 {
			if s := strArg(args, "urls"); s != "" {
				urls = strings.Fields(s)
			}
		}
		for _, u := range urls {
			argv = append(argv, u)
		}
		return runExe(exe, argv...), nil
	case "imadir":
		return runExe(exe, "dir", strArg(args, "path")), nil
	case "imamv":
		argv := []string{"mv", strArg(args, "folder_id")}
		for _, m := range arrArg(args, "media_ids") {
			argv = append(argv, m)
		}
		return runExe(exe, argv...), nil
	case "imanote":
		return runExe(exe, "note", strArg(args, "media_id")), nil
	case "imabooks":
		return runExe(exe, "books"), nil
	case "imanotes":
		argv := []string{"notes"}
		if f := strArg(args, "folder_id"); f != "" {
			argv = append(argv, f)
		}
		if n := intArg(args, "n"); n > 0 {
			if len(argv) == 1 {
				argv = append(argv, "")
			}
			argv = append(argv, fmt.Sprint(n))
		}
		return runExe(exe, argv...), nil
	case "imansou":
		argv := []string{"nsou", strArg(args, "query")}
		if boolArg(args, "content") {
			argv = append(argv, "--content")
		}
		return runExe(exe, argv...), nil
	case "imaread":
		return runExe(exe, "read", strArg(args, "note_id")), nil
	case "imanew":
		return runExe(exe, "new", strArg(args, "title"), strArg(args, "content")), nil
	case "imaadd":
		return runExe(exe, "add", strArg(args, "note_id"), strArg(args, "content")), nil
	default:
		return "", fmt.Errorf("未知工具: %s", name)
	}
}

func readResource(uri string) (string, error) {
	switch uri {
	case "imahub://help":
		return "imahub 命令总览：\n  imahub <路径> [--dry-run] [--batch N] [--kb-folder 名] [--per-dir]  上传目录\n  imahub convert <源> <目标> [-d 目录] [-e 后缀]  源码转 MD 镜像\n  imahub scan <路径>  上传前安全体检\n  imahub config init|path|show  个人配置管理\n  imahub daemon <路径> [--kb-folder 名] [--poll-ms N]  常驻后台上传\n  imahub formats / version / help [命令]\n详细用法请调用 imahub_help 工具并传 command 参数。", nil
	case "imahub://formats":
		return "IMA 支持：PDF/Word(doc,docx)/PPT(ppt,pptx)/表格(xls,xlsx,csv)/MD(md,markdown)/图片(png,jpg,jpeg,webp)/文本(txt)/导图(xmind)/音频(mp3,m4a,wav,aac)/网页(html,htm)/电子书(epub)。不支持视频与代码包，可先 convert 成 MD 镜像。", nil
	case "imahub://config":
		return "配置个人私有：kb_id / client_id / api_key 每人不同、每知识库不同，必须自己申请填写，不可共用。查找顺序：IMAHUB_CONFIG > 程序同目录 config.json > ~/.imahub/config.json；环境变量 IMA_KB_ID/IMA_CLIENT_ID/IMA_API_KEY 优先。config show 凭证自动脱敏。", nil
	case "imahub://daemon":
		return "常驻服务：进程常驻不退出、持续扫描只补未传、新增文件自动发现。自适应限速：基础间隔+±20%抖动、AIMD(成功加性提速/限流乘性降速)、429/403/5xx 指数退避(2s→4s…封顶2min)、失败不中断整轮。心跳 JSON 写 pid/轮次/累计/限速状态；SIGTERM 优雅停止。", nil
	default:
		return "", fmt.Errorf("未知资源: %s", uri)
	}
}

// Serve 启动 stdio MCP server，逐行读 JSON-RPC 并响应，stdin 关闭自然退出。
func Serve(exe string, stdin io.Reader, stdout io.Writer) error {
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 1024*1024), 4*1024*1024)
	w := bufio.NewWriter(stdout)
	defer w.Flush()
	var mu sync.Mutex
	write := func(resp rpcResponse) {
		mu.Lock()
		b, _ := json.Marshal(resp)
		w.Write(b)
		w.WriteByte('\n')
		w.Flush()
		mu.Unlock()
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			write(rpcResponse{JSONRPC: "2.0", ID: nil, Error: &rpcError{Code: -32700, Message: "解析失败"}})
			continue
		}
		// 通知类（无 id）不回响应
		if req.ID == nil {
			continue
		}
		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
		switch req.Method {
		case "initialize":
			resp.Result = map[string]interface{}{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]interface{}{
					"tools": map[string]interface{}{}, "resources": map[string]interface{}{},
				},
				"serverInfo": map[string]interface{}{"name": "imahub", "version": version},
			}
		case "ping":
			resp.Result = map[string]interface{}{}
		case "tools/list":
			resp.Result = map[string]interface{}{"tools": tools(exe)}
		case "resources/list":
			resp.Result = map[string]interface{}{"resources": resources()}
		case "resources/read":
			var p struct {
				URI string `json:"uri"`
			}
			json.Unmarshal(req.Params, &p)
			txt, err := readResource(p.URI)
			if err != nil {
				resp.Error = &rpcError{Code: -32002, Message: err.Error()}
			} else {
				resp.Result = map[string]interface{}{"contents": []map[string]interface{}{
					{"uri": p.URI, "mimeType": "text/plain", "text": txt},
				}}
			}
		case "tools/call":
			var p struct {
				Name      string                 `json:"name"`
				Arguments map[string]interface{} `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil {
				resp.Error = &rpcError{Code: -32602, Message: "参数解析失败"}
				break
			}
			if p.Arguments == nil {
				p.Arguments = map[string]interface{}{}
			}
			txt, err := callTool(exe, p.Name, p.Arguments)
			if err != nil {
				resp.Result = map[string]interface{}{"content": []map[string]interface{}{
					{"type": "text", "text": err.Error()},
				}, "isError": true}
			} else {
				resp.Result = map[string]interface{}{"content": []map[string]interface{}{
					{"type": "text", "text": txt},
				}, "isError": false}
			}
		default:
			resp.Error = &rpcError{Code: -32601, Message: "未知方法: " + req.Method}
		}
		write(resp)
	}
	return sc.Err()
}
