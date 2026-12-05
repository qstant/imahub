package guard

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SelfPath 返回当前可执行文件真实路径（解析符号链接）。
// 优先 os.Executable（/proc/self/exe）；某些受限环境 procfs 不可用时，
// 退化用 argv[0]（绝对路径 / 相对路径 / PATH 裸名）定位，保证防伪校验不中断。
func SelfPath() string {
	p, err := os.Executable()
	if err == nil && p != "" {
		return resolve(p)
	}
	a0 := os.Args[0]
	if a0 == "" {
		return ""
	}
	if filepath.IsAbs(a0) || strings.ContainsRune(a0, os.PathSeparator) {
		if abs, e := filepath.Abs(a0); e == nil {
			return resolve(abs)
		}
		return resolve(a0)
	}
	if found, e := exec.LookPath(a0); e == nil {
		return resolve(found)
	}
	return ""
}

func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// HashFile 计算文件 SHA-256，返回 (hex, 字节数, error)。
func HashFile(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// SidecarPath 推导签名侧车文件路径（与二进制同目录同名 .sig.json）。
func SidecarPath(bin string) string {
	return bin + ".sig.json"
}

// Code 生成对外防伪码：IMAHUB-<版本>-<哈希前16>-<签名前8>。
func Code(version, sha, sig string) string {
	s := strings.ToUpper(strings.ReplaceAll(sha, "-", ""))
	if len(s) > 16 {
		s = s[:16]
	}
	g := strings.ToUpper(sig)
	if len(g) > 8 {
		g = g[:8]
	}
	return fmt.Sprintf("IMAHUB-%s-%s-%s", version, s, g)
}
