package config

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config 是 imahub 的全部运行配置。只需配 kb_id 即可用；其余均有安全默认。
type Config struct {
	KBID              string   `json:"kb_id"`
	ClientID          string   `json:"client_id"`
	APIKey            string   `json:"api_key"`
	KBFolder          string   `json:"kb_folder"`
	StateDir          string   `json:"state_dir"`
	ThrottleMS        int      `json:"throttle_ms"`
	ExcludeDirs       []string `json:"exclude_dirs"`
	ExcludeFiles      []string `json:"exclude_files"`
	MirrorExcludeDirs []string `json:"mirror_exclude_dirs"`
	MirrorExcludeExts []string `json:"mirror_exclude_exts"`
	DaemonPollMS    int      `json:"daemon_poll_ms"`
	DaemonMinMS     int      `json:"daemon_min_ms"`
	DaemonMaxMS     int      `json:"daemon_max_ms"`
	DaemonJitter    float64  `json:"daemon_jitter"`
	DaemonHeartbeat string   `json:"daemon_heartbeat"`
}

// Default 返回带安全默认的配置（凭证留空，运行时由环境变量或 config 覆盖）。
func Default() *Config {
	return &Config{
		StateDir:          "~/.imahub/state",
		ThrottleMS:        250,
		ExcludeDirs:       []string{".git", ".svn", ".cache", "node_modules", "__pycache__", "回收站", "vendor"},
		ExcludeFiles:      []string{"config.json"},
		MirrorExcludeDirs: []string{".git", ".svn", "node_modules", "__pycache__", "回收站", "vendor", "bin", "dist", "build"},
		MirrorExcludeExts: []string{"pyc", "so", "o", "a", "exe", "dll", "zip", "tar", "gz", "db", "sqlite"},
		DaemonPollMS: 30000,
		DaemonMinMS: 100,
		DaemonMaxMS: 60000,
		DaemonJitter: 0.20,
		DaemonHeartbeat: "~/.imahub/state/heartbeat.json",
	}
}

// ConfigPath 返回配置文件路径：优先 IMAHUB_CONFIG 环境变量，其次命令真实所在目录的 config.json，
// 再次当前目录 config.json，最后 ~/.imahub/config.json。
// 关键：通过 PATH 调用命令时 argv[0] 只是名字，必须用 exec.LookPath 解析出真实路径，否则找不到同目录配置。
func ConfigPath() string {
	if p := os.Getenv("IMAHUB_CONFIG"); p != "" {
		return p
	}
	candidates := []string{}

	// 1) 通过 PATH 调用时：LookPath 解析命令真实路径，取其同目录
	if lp, err := exec.LookPath(os.Args[0]); err == nil {
		if abs, err := filepath.Abs(lp); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(abs), "config.json"))
		}
	}
	// 2) os.Executable（含软链解析）
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "config.json"))
		if rp, err := filepath.EvalSymlinks(exe); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(rp), "config.json"))
		}
	}
	// 3) argv[0] 带路径时
	if len(os.Args) > 0 && strings.ContainsRune(os.Args[0], os.PathSeparator) {
		if a, err := filepath.Abs(os.Args[0]); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(a), "config.json"))
		}
	}
	// 4) 当前目录
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "config.json"))
	}
	// 4b) 项目标准路径兜底(本项目正本配置所在；仅当文件存在时命中，不影响其他机器)
	projCfg := filepath.Join(os.Getenv("HOME"), ".imahub/config.json")
	candidates = append(candidates, projCfg)
	for _, p := range candidates {
		if st, e := os.Stat(p); e == nil && !st.IsDir() {
			return p
		}
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".imahub", "config.json")
}

// Load 读取配置并应用环境变量覆盖。
func Load(path string) (*Config, error) {
	c := Default()
	if path == "" {
		path = ConfigPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置失败 %s: %w", path, err)
	}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("配置格式错误 %s: %w", path, err)
	}
	// 环境变量优先（凭证可不放文件）
	if v := os.Getenv("IMA_CLIENT_ID"); v != "" {
		c.ClientID = v
	}
	if v := os.Getenv("IMA_API_KEY"); v != "" {
		c.APIKey = v
	}
	if v := os.Getenv("IMA_KB_ID"); v != "" {
		c.KBID = v
	}
	if c.KBID == "" || strings.HasPrefix(c.KBID, "ima_kb_XXXX") {
		return nil, fmt.Errorf("配置缺少 kb_id（这是唯一必填项，请填你自己的值；模板占位符无效）")
	}
	if c.StateDir == "" {
		c.StateDir = "~/.imahub/state"
	}
	if strings.HasPrefix(c.StateDir, "~") {
		h, _ := os.UserHomeDir()
		c.StateDir = filepath.Join(h, strings.TrimPrefix(c.StateDir, "~"))
	}
	if strings.HasPrefix(c.DaemonHeartbeat, "~") {
		h, _ := os.UserHomeDir()
		c.DaemonHeartbeat = filepath.Join(h, strings.TrimPrefix(c.DaemonHeartbeat, "~"))
	}

	return c, nil
}

// SaveTemplate 在指定路径写出配置模板（首次 config init 用）。
// 若配置已存在则拒绝覆盖，避免冲掉使用者已填好的个人凭证。
func SaveTemplate(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("配置已存在，未覆盖（保护你已填好的个人凭证）: %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	c := Default()
	c.KBID = "ima_kb_XXXXXXXX"
	c.ClientID = "在此填你的 client_id 或设环境变量 IMA_CLIENT_ID"
	c.APIKey = "在此填你的 api_key 或设 IMA_API_KEY"
	data, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path, data, 0600)
}
