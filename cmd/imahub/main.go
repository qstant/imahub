package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"imahub/guard"

	"imahub/internal/config"
	"imahub/internal/ima"
	"imahub/internal/mirror"
)

const version = "2.1.2"

func usage() {
	fmt.Println(`imahub — IMA 知识库上传与源码镜像工具  v` + version + `
单二进制 / 零运行时依赖 / 支持 linux-amd64 与 linux-arm64

════════════════════════════════════════════
【三步上手】
  1) imahub config init          生成个人配置模板
     编辑 config.json，填入你自己的 kb_id / client_id / api_key
     （每人、每个知识库都不同，详见【配置说明】）
  2) imahub /你的目录 --dry-run   先干跑看清单，确认无误
  3) imahub /你的目录             正式上传（按目录层级镜像，可断点续传）

【全部命令】
  imahub <路径> [选项]                上传目录到知识库
      --dry-run          只列清单，不实际上传
      --batch N          本轮最多传 N 个，再跑一遍自动续传
      --kb-folder 名     指定库内一级目录（覆盖配置）
      --per-dir          每个一级子目录用其目录名作库内目录
      --no-scan          跳过密钥自检（不建议）
  imahub daemon <目录...> [选项]      常驻后台持续上传（进程不停、自适应限速、抗限流）
      --kb-folder 名     指定库内一级目录（覆盖配置）
      --per-dir          每个一级子目录用其目录名作库内目录
      --batch N          每轮最多传 N 个（控制单轮量）
      --poll-ms N        每轮之间等待毫秒（默认 30000）
      --heartbeat 路径   健康状态文件（默认 state_dir/heartbeat.json）
      别名：serve / 常驻；按 Ctrl+C 或 kill -TERM 优雅停止
  imahub mcp serve                    启动 MCP 服务（stdio），让 AI 助手发现并调用全部能力
      imahub mcp                      查看 MCP 接入说明
  imahub convert <源> <目标> [选项]   源码转 MD 镜像（层级完全对齐）
      -d / --exclude-dir 名    排除目录（可多次）
      -e / --exclude-ext 后缀  排除后缀（可多次）
      -f / --force             覆盖已存在镜像
      别名：cv / 转换
  imahub scan <路径>                  上传前安全体检：列出含疑似密钥、会被拒传的文件
      别名：体检 / 检查
  imahub config init                  生成配置模板（首次使用）
  imahub config path                  显示当前使用的配置文件路径
  imahub config show                  显示当前配置（凭证自动脱敏）
  imahub formats                      列出 IMA 支持的全部格式与大小上限（别名：格式）
  imahub version                      显示版本（别名：-v / --version）
  imahub verify                       防伪验真：验签+哈希比对+防伪码（别名：验真/防伪）
  imahub help [命令]                  本帮助；help <命令> 查看单项详解（别名：-h / --help）

【配置说明 · 重要】
  kb_id / client_id / api_key 是你个人的私有凭证：
   · 每个人不同、每个知识库也不同——请自己申请、自己填写，切勿共用或照抄
   · kb_id 在你自己的 IMA 知识库页面获取，形如 ima_kb_XXXXXXXX
   · 可写进 config.json；也可用环境变量 IMA_KB_ID / IMA_CLIENT_ID / IMA_API_KEY（优先）
   · 配置查找顺序：IMAHUB_CONFIG > 程序同目录 config.json > ~/.imahub/config.json
   · config show 可查看当前配置（凭证自动脱敏），密钥零外泄

【安全机制】
  上传前自动密钥自检（sk- 前缀 / 私钥块 / 凭据赋值），命中即拒传；
  断点续传状态在 state_dir，中断重跑只补未传；重名自动加时间戳避免检索串味。
  常驻模式自适应限速：基础间隔+抖动+AIMD（成功加性提速、限流乘性降速）+429 指数退避，
  连续失败自动冷静，不与同 API 的其他调用方对抗；心跳文件实时写出 pid/轮次/速率/限速状态。
  MCP 融合：imahub mcp serve 把上述能力注册为标准 MCP 工具/资源，AI 可直接发现与调用。

【防伪验真】
  imahub verify 输出防伪码 IMAHUB-<版本>-<哈希前16>-<签名前8>；
  发布后请核对官方公示 SHA-256，哈希对不上即非原装正品。
  默认告警；设 IMAHUB_GUARD=strict 让篡改件拒绝运行。

【示例】
  imahub help convert                         查看 convert 详解
  imahub ./文档 --dry-run                     先干跑核清单
  imahub ./源码 ./镜像 -d .git -d node_modules 转 MD 镜像
  imahub ./镜像 --kb-folder 源码镜像 --batch 100  挂库内目录、分批上传
  imahub daemon ./镜像 --kb-folder 源码镜像 --poll-ms 60000  常驻后台持续上传（Ctrl+C 停止）`)
}

// helpTopic 输出单个命令的详解，让使用者一看就懂。
func helpTopic(cmd string) {
	switch cmd {
	case "upload", "上传", "<路径>":
		fmt.Println(`【上传】imahub <路径> [选项]
把目录里 IMA 支持的文件按原有目录层级上传到你的知识库；不支持的格式自动跳过。
选项：
  --dry-run            只列待传清单，不上传（强烈建议先跑）
  --batch N            本轮最多传 N 个；中断后再跑同命令自动续传
  --kb-folder 名       指定库内一级目录（覆盖 config.json 的 kb_folder）
  --per-dir            每个一级子目录用其目录名作库内子目录
  --no-scan            跳过密钥自检（不建议，仅在确认安全时用）
示例：
  imahub ./文档 --dry-run
  imahub ./文档 --kb-folder 我的资料 --batch 100`)
	case "mcp":
		fmt.Println(`【MCP 服务】imahub mcp serve
启动标准 MCP（Model Context Protocol）stdio 服务，把 imahub 的全部能力暴露为工具与资源，
让 AI 助手能「发现它、看见用法、直接调用」，以后用起来非常方便。
工具（tools/list，均带 inputSchema 说明用法）：
  imahub_help / imahub_version / imahub_formats / imahub_config
  imahub_scan / imahub_upload / imahub_convert / imahub_daemon / imahub_mcp_health
  IMA 工具（短名，imadir/imamv/imatree 等）：
  imalib / imatree / imasou / imafind / imaqu / imaurl
  imadir / imamv / imanote / imabooks / imanotes / imansou
  imaread / imanew / imaadd 等共 24 工具；用 tools/list 获取完整清单与用法。
  MCP 工具须经 mcp serve 调用，不能直接用 imahub <工具名>。
资源（resources/list）：imahub://help / formats / config / daemon
客户端接入（stdio）：command=imahub  args=[mcp, serve]
示例：printf '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}\n' | imahub mcp serve`)
	case "daemon", "serve", "常驻":
		fmt.Println(`【常驻后台上传】imahub daemon <目录...> [选项]
进程持续运行、不传完就退；每轮只补未传文件，中途新增文件下一轮自动发现并续传。
自适应限速：基础间隔+随机抖动；连续成功逐步加速，命中 429/403/5xx 立即降速并指数退避，
连续失败额外冷静，绝不疯狂重试打爆 API；状态实时写入心跳文件供监控。
选项：
  --kb-folder 名       库内一级目录（覆盖 config.json）
  --per-dir            每个一级子目录用其目录名作库内子目录
  --batch N            每轮最多传 N 个（控制单轮上传量）
  --poll-ms N          轮次间等待毫秒（默认 30000，最小 1000）
  --heartbeat 路径     心跳状态文件路径（默认 state_dir/heartbeat.json）
停止：按 Ctrl+C 或 kill -TERM，完成当前文件后优雅退出，状态已存盘，重跑自动续传。
心跳内容：pid / 轮次 / 累计上传 / 限速状态 / 最近一轮结果。
示例：
  imahub daemon ./文档 --kb-folder 我的资料 --poll-ms 60000
  imahub serve /path/to/资料 --per-dir --heartbeat /tmp/daemon.json`)

	case "convert", "cv", "转换":
		fmt.Println(`【源码转 MD 镜像】imahub convert <源目录> <目标目录> [选项]
把源码逐文件转成 .md，目录层级与源码完全对齐，并为每个目录生成 INDEX.md 导航。
代码类文件（py/go/js 等）不被 IMA 直接接受，先转镜像再上传。
选项：
  -d / --exclude-dir 名    排除目录名（可多次），如 -d .git -d node_modules
  -e / --exclude-ext 后缀  排除文件后缀（可多次），如 -e json -e yaml
  -f / --force             覆盖已存在的镜像文件
示例：
  imahub convert ./projects/ant ./镜像 -d .git -d bin -e pyc
  imahub convert ./src ./镜像 && imahub ./镜像 --kb-folder 源码镜像`)
	case "scan", "体检", "检查":
		fmt.Println(`【上传前安全体检】imahub scan <路径>
扫描目录内所有支持格式的文件，列出含疑似密钥、会被上传自检拒传的文件。
正式上传前先体检，避免密钥类内容入库。
示例：
  imahub scan ./文档`)
	case "config":
		fmt.Println(`【配置管理】imahub config init|path|show
  init  生成配置模板到当前配置路径（首次使用）
  path  显示当前使用的配置文件绝对路径
  show  显示当前配置（client_id/api_key 自动脱敏）
配置里 kb_id / client_id / api_key 是个人私有凭证：每人不同、每库不同，请自己申请填写。
也可用环境变量 IMA_KB_ID / IMA_CLIENT_ID / IMA_API_KEY 覆盖（优先于文件）。
配置查找顺序：IMAHUB_CONFIG > 程序同目录 config.json > ~/.imahub/config.json`)
	case "formats", "格式":
		printFormats()
	case "version", "-v", "--version":
		fmt.Println("imahub v" + version)
	case "libs", "tree", "sou", "find", "qu", "url", "dir", "mv", "note", "books", "notes", "nsou", "read", "new", "add", "库", "树", "搜", "找", "取", "网页", "建夹", "移", "笔", "本", "记", "搜笔", "读", "新建", "追加":
		fmt.Println(`【知识库操作命令 · ima 系列（动词与对象分离，带空格书写）】
  ima libs                    列出全部知识库
  ima tree <库ID>             列知识库目录树(完整 media_id)
  ima sou  <库ID> <词> [条数]  全文检索(标题+ID)
  ima find <库ID> <词> [条数]  增强检索(标题+相关度+正文首段) ← 推荐
  ima qu   <media_id>         拉取文件原文到本地
  ima url  <库ID> <URL...>    导入网页到知识库(≤10)
  ima dir  <库内路径>         幂等建文件夹(支持 a/b/c)，返回 folder_id
  ima mv   <目标folder_id> <media_id...>   移动归档(≤10，KB无删除接口)
  ima note <media_id>         按 media_id 取笔记正文
  ima books                   列笔记本(folder_id+篇数)
  ima notes [folder_id] [条数] 列笔记本下笔记
  ima nsou <词>               笔记搜索
  ima read <note_id>          读笔记全文
  ima new  <标题> <内容>      新建笔记
  ima add  <note_id> <内容>   追加笔记内容
说明：ima 是 imahub 的短称；命令书写一律带空格、动词对象分离，不连写。`)
	// FIX v2.1.2 (P5): help <MCP工具名> 不再报未知命令，指向 mcp 帮助。
	case "imalib", "imatree", "imasou", "imafind", "imaqu", "imaurl", "imadir",
		"imamv", "imanote", "imabooks", "imanotes", "imansou", "imaread",
		"imanew", "imaadd":
		fmt.Println("该工具是 MCP 工具，须经 mcp serve 调用。用法见下：")
		helpTopic("mcp")
	default:
		fmt.Println("未知命令:", cmd)
		fmt.Println("用 imahub help 查看全部命令。")
	}
}

func main() {
	guard.StartupCheck() // v1.4.0: 防伪自检唯一接入点（升级功能不动此行）
	if len(os.Args) < 2 {
		usage()
		return
	}
	cmd := os.Args[1]
	switch cmd {
	// imahub 全功能命令（ima 短名，无下划线减号）
	case "libs", "树库", "列库", "tree", "树", "sou", "搜", "search", "qu", "取", "pull", "url", "网页", "dir", "建夹", "mkdir", "mv", "移", "move", "note", "笔", "books", "本", "notes", "记", "nsou", "搜笔", "read", "读", "new", "新建", "add", "追加", "find", "增强检索", "找":
		handleOps(cmd, os.Args[2:])
	case "up", "上传", "upload":
		handleUpload(os.Args[2:])
	case "verify", "验真", "防伪":
		r := guard.Verify()
		fmt.Print(r.Text())
	case "version", "-v", "--version":
		fmt.Println("imahub v" + version)
	case "formats", "格式":
		printFormats()
	case "config":
		handleConfig(os.Args[2:])
	case "mcp":
		handleMCP(os.Args[2:])
	case "daemon", "serve", "常驻":
		if len(os.Args) > 2 && (os.Args[2] == "status" || os.Args[2] == "状态" || os.Args[2] == "stat") {
			daemonStatus(os.Args[3:])
		} else {
			handleDaemon(os.Args[2:])
		}
	case "scan", "体检", "检查":
		handleScan(os.Args[2:])
	case "convert", "cv", "转换":
		handleConvert(os.Args[2:])
	case "help", "-h", "--help":
		if len(os.Args) > 2 {
			helpTopic(os.Args[2])
		} else {
			usage()
		}
	default:
		handleUpload(os.Args[1:])
	}
}

func printFormats() {
	fmt.Println("IMA 知识库支持格式（media_type / 单文件上限）:")
	fmt.Println("  PDF     pdf                  mt=1    200MB")
	fmt.Println("  Word    doc docx             mt=3    200MB")
	fmt.Println("  PPT     ppt pptx             mt=4    200MB")
	fmt.Println("  表格    xls xlsx csv         mt=5    10MB")
	fmt.Println("  MD      md markdown          mt=7    10MB")
	fmt.Println("  图片    png jpg jpeg webp    mt=9    30MB")
	fmt.Println("  文本    txt                  mt=13   10MB")
	fmt.Println("  导图    xmind                mt=14   10MB")
	fmt.Println("  音频    mp3 m4a wav aac      mt=15   200MB")
	fmt.Println("  网页    html htm             mt=20   20MB")
	fmt.Println("  电子书  epub                 mt=21   50MB")
	fmt.Println("不支持（自动跳过）: 视频 mp4/avi/mov/mkv 等；代码 py/go/js 与压缩包 zip 等（可先 convert 成 MD 镜像再传）")
}

func handleConfig(args []string) {
	if len(args) == 0 {
		fmt.Println("用法: imahub config init|path|show")
		return
	}
	switch args[0] {
	case "init":
		p := config.ConfigPath()
		if err := config.SaveTemplate(p); err != nil {
			fmt.Println("生成配置失败:", err)
			os.Exit(1)
		}
		fmt.Println("已生成配置模板:", p, "（请填入你自己的 kb_id / client_id / api_key）")
	case "path":
		fmt.Println(config.ConfigPath())
	case "show":
		c, err := config.Load("")
		if err != nil {
			fmt.Println("读取配置失败:", err)
			os.Exit(1)
		}
		mask := func(s string) string {
			if len(s) <= 8 {
				return "****"
			}
			return s[:4] + "****" + s[len(s)-4:]
		}
		fmt.Printf("kb_id: %s\nclient_id: %s\napi_key: %s\nkb_folder: %s\nstate_dir: %s\n",
			c.KBID, mask(c.ClientID), mask(c.APIKey), c.KBFolder, c.StateDir)
		fmt.Printf("daemon: poll=%dms min=%dms max=%dms jitter=%.2f heartbeat=%s\n",
			c.DaemonPollMS, c.DaemonMinMS, c.DaemonMaxMS, c.DaemonJitter, c.DaemonHeartbeat)
	}
}

// handleScan 上传前安全体检：扫描目录内所有支持格式文件，列出含疑似密钥会被拒传的文件。
func handleScan(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: imahub scan <路径>   # 上传前体检，列出含疑似密钥会被拒传的文件")
		os.Exit(1)
	}
	c, err := config.Load("")
	if err != nil {
		fmt.Println("配置错误:", err)
		os.Exit(1)
	}
	opt := ima.UploadOptions{ExcludeDirs: c.ExcludeDirs, ExcludeFiles: c.ExcludeFiles}
	total, safe, risky := 0, 0, 0
	for _, dir := range args {
		files, _ := ima.ScanDir(dir, opt)
		for _, f := range files {
			total++
			if ok, why := ima.SecurityScan(f.Abs); ok {
				safe++
			} else {
				risky++
				fmt.Printf("RISK %s <- %s\n", f.Rel, why)
			}
		}
	}
	fmt.Printf("[scan] 体检完成: 支持格式 %d · 安全 %d · 风险(会被拒传) %d\n", total, safe, risky)
	if risky > 0 {
		fmt.Println("提示: 上述风险文件含疑似密钥，上传时会被自动拦截；确认无误可用 --no-scan 强跳（不建议）。")
	}
}

func handleConvert(args []string) {
	if len(args) < 2 {
		fmt.Println("用法: imahub convert <源目录> <目标目录> [--exclude-dir 名称] [--exclude-ext 后缀] [--force]")
		os.Exit(1)
	}
	src, dst := args[0], args[1]
	opt := mirror.Options{SrcDir: src, OutDir: dst,
		ExcludeDirs: []string{}, ExcludeExts: []string{}}
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--exclude-dir", "-d":
			if i+1 < len(args) {
				i++
				opt.ExcludeDirs = append(opt.ExcludeDirs, args[i])
			}
		case "--exclude-ext", "-e":
			if i+1 < len(args) {
				i++
				opt.ExcludeExts = append(opt.ExcludeExts, strings.TrimPrefix(args[i], "."))
			}
		case "--force", "-f":
			opt.Force = true
		}
	}
	res, err := mirror.Run(opt)
	if err != nil {
		fmt.Println("转换失败:", err)
		os.Exit(1)
	}
	fmt.Printf("[convert] 完成: 源码 %d 个 → MD 镜像 %d 个 · 跳过 %d · 建目录 %d · 目标 %s\n",
		res.Files+res.Skipped, res.Files, res.Skipped, res.Dirs, dst)
	_ = filepath.Separator
}

func handleUpload(args []string) {
	// 解析 flag
	dirs := []string{}
	kbFolder := ""
	dryRun := false
	batch := 0
	perDir := false
	noScan := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--no-scan":
			noScan = true
		case a == "--per-dir":
			perDir = true
		case a == "--batch":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &batch)
			}
		case a == "--kb-folder":
			if i+1 < len(args) {
				i++
				kbFolder = args[i]
			}
		case strings.HasPrefix(a, "-"):
			fmt.Println("未知参数:", a)
			os.Exit(1)
		default:
			dirs = append(dirs, a)
		}
	}
	if len(dirs) == 0 {
		usage()
		return
	}
	c, err := config.Load("")
	if err != nil {
		fmt.Println("配置错误:", err)
		os.Exit(1)
	}
	if kbFolder == "" {
		kbFolder = c.KBFolder
	}
	client := ima.New(c.KBID, c.ClientID, c.APIKey, kbFolder, c.ThrottleMS)
	opt := ima.UploadOptions{
		LocalDirs: dirs, PerDirFolder: perDir, DryRun: dryRun, Batch: batch, NoScan: noScan,
		StateDir: c.StateDir, ExcludeDirs: c.ExcludeDirs, ExcludeFiles: c.ExcludeFiles,
	}
	for _, d := range dirs {
		stat, err := os.Stat(d)
		if err != nil {
			fmt.Println("跳过（路径不存在）:", d)
			continue
		}
		if !stat.IsDir() {
			// 单文件：直接走 UploadOne（资料 0007/0009 约定 upload <文件> 可用）
			oneFolder := kbFolder
			if oneFolder == "" { oneFolder = c.KBFolder }
			fid, e := client.ResolveFolder(oneFolder)
			if e != nil {
				fmt.Println("上传出错:", d, e)
				continue
			}
			if name, e := client.UploadOne(d, fid); e != nil {
				fmt.Println("上传出错:", d, e)
			} else {
				fmt.Println("OK  ", d, "→ "+name)
			}
			continue
		}
		folder := kbFolder
		if perDir {
			// FIX v2.1.2 (P2): kbFolder 已显式指定时，直接以它为一级目录，不再拼源 basename，
			// 避免 --kb-folder X --per-dir 形成 X/<源basename>/... 双层嵌套。
			if folder == "" {
				folder = filepath.Base(filepath.Clean(d))
			}
		}
		if _, err := client.UploadDir(opt, d, folder); err != nil {
			fmt.Println("上传出错:", d, err)
		}
	}
}
