package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"imahub/internal/config"
	"imahub/internal/ima"
)

// daemonHeartbeat 是常驻服务的健康状态文件，供外部监控进程是否存活、速率如何。
type daemonHeartbeat struct {
	PID        int      `json:"pid"`
	StartedAt  string   `json:"started_at"`
	UpdatedAt  string   `json:"updated_at"`
	Rounds     int      `json:"rounds"`
	Stopping   bool     `json:"stopping"`
	Limiter    string   `json:"limiter"`
	Dirs       []string `json:"dirs"`
	LastResult string   `json:"last_result"`
	TotalSent  int      `json:"total_sent"`
	TotalFail  int      `json:"total_fail"`
	TotalSkip  int      `json:"total_skip"`
}

// handleDaemon 常驻后台上传：持续扫描目录、只补未传、被限流自动退避、收到信号优雅停止。
func handleDaemon(args []string) {
	dirs := []string{}
	kbFolder := ""
	perDir := false
	batch := 0
	noScan := false
	pollMS := 0
	heartbeat := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--per-dir":
			perDir = true
		case a == "--no-scan":
			noScan = true
		case a == "--kb-folder":
			if i+1 < len(args) {
				i++
				kbFolder = args[i]
			}
		case a == "--batch":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &batch)
			}
		case a == "--poll-ms":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &pollMS)
			}
		case a == "--heartbeat":
			if i+1 < len(args) {
				i++
				heartbeat = args[i]
			}
		case strings.HasPrefix(a, "-"):
			fmt.Println("未知参数:", a)
			os.Exit(1)
		default:
			dirs = append(dirs, a)
		}
	}
	if len(dirs) == 0 {
		fmt.Println("用法: imahub daemon <目录...> [--kb-folder 名] [--per-dir] [--batch N] [--poll-ms 30000] [--heartbeat 路径]")
		fmt.Println("      imahub serve / imahub 常驻 为同义命令；按 Ctrl+C 或 kill -TERM 优雅停止。")
		os.Exit(1)
	}

	c, err := config.Load("")
	if err != nil {
		fmt.Println("配置错误:", err)
		os.Exit(1)
	}
	if kbFolder == "" {
		kbFolder = c.KBFolder
	}
	if pollMS <= 0 {
		pollMS = c.DaemonPollMS
	}
	if pollMS < 1000 {
		pollMS = 1000
	}
	if heartbeat == "" {
		heartbeat = c.DaemonHeartbeat
	}
	if heartbeat == "" {
		heartbeat = filepath.Join(c.StateDir, "heartbeat.json")
	}

	client := ima.New(c.KBID, c.ClientID, c.APIKey, kbFolder, c.ThrottleMS)
	client.Limiter.SetBounds(c.DaemonMinMS, c.DaemonMaxMS, c.DaemonJitter)

	stopCh := make(chan struct{})
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("[daemon] 收到停止信号，完成当前文件后优雅退出…")
		close(stopCh)
	}()
	checkStop := func() bool {
		select {
		case <-stopCh:
			return true
		default:
			return false
		}
	}

	opt := ima.UploadOptions{
		LocalDirs: dirs, PerDirFolder: perDir, DryRun: false, Batch: batch, NoScan: noScan,
		StateDir: c.StateDir, ExcludeDirs: c.ExcludeDirs, ExcludeFiles: c.ExcludeFiles,
		StopCh: stopCh,
	}

	hb := &daemonHeartbeat{PID: os.Getpid(), StartedAt: time.Now().Format(time.RFC3339), Dirs: dirs}
	writeHeartbeat := func() {
		hb.UpdatedAt = time.Now().Format(time.RFC3339)
		hb.Limiter = client.Limiter.Status()
		data, _ := json.MarshalIndent(hb, "", "  ")
		tmp := heartbeat + ".tmp"
		if err := os.MkdirAll(filepath.Dir(heartbeat), 0755); err == nil {
			if err := os.WriteFile(tmp, data, 0644); err == nil {
				_ = os.Rename(tmp, heartbeat)
			}
		}
	}

	fmt.Printf("[daemon] 常驻启动 pid=%d 目录=%d 轮询=%dms 心跳=%s\n", hb.PID, len(dirs), pollMS, heartbeat)
	fmt.Printf("[daemon] 自适应限速: %s\n", client.Limiter.Status())
	fmt.Println("[daemon] 按 Ctrl+C / kill -TERM 优雅停止（完成当前文件后退出）")
	writeHeartbeat()

	for {
		if checkStop() {
			hb.Stopping = true
			writeHeartbeat()
			fmt.Println("[daemon] 已停止，状态已写入心跳文件。")
			return
		}

		roundStart := time.Now()
		hb.Rounds++
		roundSent, roundFail, roundSkip := 0, 0, 0
		for _, d := range dirs {
			if checkStop() {
				hb.Stopping = true
				writeHeartbeat()
				fmt.Println("[daemon] 已停止，状态已写入心跳文件。")
				return
			}
			stat, err := os.Stat(d)
			if err != nil || !stat.IsDir() {
				fmt.Println("[daemon] 跳过（目录不存在）:", d)
				continue
			}
			folder := kbFolder
			if perDir {
				folder = strings.TrimSuffix(kbFolder, "/")
				base := filepath.Base(filepath.Clean(d))
				if folder == "" {
					folder = base
				} else {
					folder = folder + "/" + base
				}
			}
			fmt.Printf("[daemon] 轮次%d 扫描 %s → 库/%s\n", hb.Rounds, d, folder)
			res, err := client.UploadDir(opt, d, folder)
			if err != nil {
				fmt.Println("[daemon] 上传出错:", d, err)
				roundFail++
			} else {
				roundSent += res.Sent
				roundFail += res.Failed
				roundSkip += res.Skipped
			}
			writeHeartbeat()
		}
		hb.TotalSent += roundSent
		hb.TotalFail += roundFail
		hb.TotalSkip += roundSkip
		hb.LastResult = fmt.Sprintf("round=%d sent=%d fail=%d skip=%d elapsed=%s",
			hb.Rounds, roundSent, roundFail, roundSkip, time.Since(roundStart).Round(time.Second))
		writeHeartbeat()
		fmt.Printf("[daemon] 轮次%d 汇总: %s · 限速 %s\n", hb.Rounds, hb.LastResult, client.Limiter.Status())

		if roundFail > 0 {
			extra := time.Duration(roundFail) * 2 * time.Second
			if extra > 30*time.Second {
				extra = 30 * time.Second
			}
			fmt.Printf("[daemon] 本轮有失败，额外冷静 %s 再继续\n", extra)
			select {
			case <-stopCh:
			case <-time.After(extra):
			}
		}

		fmt.Printf("[daemon] 等待下一轮 %dms（Ctrl+C 可随时停止）\n", pollMS)
		select {
		case <-stopCh:
			hb.Stopping = true
			writeHeartbeat()
			fmt.Println("[daemon] 已停止，状态已写入心跳文件。")
			return
		case <-time.After(time.Duration(pollMS) * time.Millisecond):
		}
	}
}

// daemonStatus 查询常驻服务状态：只读 pid 文件与心跳文件并判活，
// 绝不启动常驻进程、绝不进入轮询循环，保证秒回、不阻塞。
// 与 run_daemon.sh 的 status 分支同口径：pidfile 判活 + 心跳内容展示。
func daemonStatus(args []string) {
	home, _ := os.UserHomeDir()
	c, _ := config.Load("")
	if c == nil {
		c = config.Default()
	}

	hbCandidates := []string{}
	if c.DaemonHeartbeat != "" {
		hbCandidates = append([]string{c.DaemonHeartbeat}, hbCandidates...)
	}
	if home != "" {
		hbCandidates = append(hbCandidates, filepath.Join(home, ".imahub/state/heartbeat.json"))
	}
	if c.StateDir != "" {
		hbCandidates = append(hbCandidates, filepath.Join(c.StateDir, "heartbeat.json"))
	}
	pidCandidates := []string{}
	if home != "" {
		pidCandidates = append(pidCandidates, filepath.Join(home, ".imahub/state/daemon.pid"))
	}
	// 允许命令行覆盖：--heartbeat 路径 / --pidfile 路径
	for i := 0; i < len(args); i++ {
		if args[i] == "--heartbeat" && i+1 < len(args) {
			hbCandidates = append([]string{args[i+1]}, hbCandidates...)
			i++
		}
		if args[i] == "--pidfile" && i+1 < len(args) {
			pidCandidates = append([]string{args[i+1]}, pidCandidates...)
			i++
		}
	}

	hbPath := ""
	for _, p := range hbCandidates {
		if _, err := os.Stat(p); err == nil {
			hbPath = p
			break
		}
	}
	pid, pidPath := 0, ""
	for _, p := range pidCandidates {
		if b, err := os.ReadFile(p); err == nil {
			var v int
			if _, err := fmt.Sscanf(strings.TrimSpace(string(b)), "%d", &v); err == nil && v > 0 {
				pid, pidPath = v, p
				break
			}
		}
	}
	alive := pid > 0 && syscall.Kill(pid, 0) == nil

	fmt.Println("【imahub 常驻服务状态】")
	if alive {
		fmt.Printf("运行中: 是  pid=%d  (来源 %s)\n", pid, pidPath)
	} else if pid > 0 {
		fmt.Printf("运行中: 否  pid=%d 已不在运行  (来源 %s)\n", pid, pidPath)
	} else {
		fmt.Println("运行中: 否  （未找到有效 pid 文件，服务未启动）")
	}

	if hbPath != "" {
		fmt.Printf("心跳文件: %s\n", hbPath)
		if b, err := os.ReadFile(hbPath); err == nil {
			var hb daemonHeartbeat
			if json.Unmarshal(b, &hb) == nil {
				fmt.Printf("  启动时间: %s\n", hb.StartedAt)
				fmt.Printf("  更新时间: %s\n", hb.UpdatedAt)
				fmt.Printf("  累计轮次: %d\n", hb.Rounds)
				fmt.Printf("  累计上传: sent=%d fail=%d skip=%d\n", hb.TotalSent, hb.TotalFail, hb.TotalSkip)
				fmt.Printf("  限速状态: %s\n", hb.Limiter)
				fmt.Printf("  最近结果: %s\n", hb.LastResult)
				fmt.Printf("  监控目录: %d 个\n", len(hb.Dirs))
				if !alive && hb.PID > 0 && syscall.Kill(hb.PID, 0) == nil {
					fmt.Printf("  （心跳记录 pid=%d 仍存活）\n", hb.PID)
				}
			} else {
				fmt.Println("  --- 心跳原始内容 ---")
				fmt.Println(string(b))
			}
		}
	} else {
		fmt.Println("心跳文件: 未找到（服务可能从未启动）")
	}
}
