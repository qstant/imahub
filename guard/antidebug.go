package guard

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// sandboxTracer 判断该 TracerPid 是否来自已知容器/沙箱（proot/Termux/qemu 等）。
// 这类 ptrace 用于文件系统重定向而非调试，应放行，避免防伪误报 DEBUGGED。
func sandboxTracer(pid int) bool {
	// 1) 用户显式声明沙箱（兜底开关）
	for _, k := range []string{"EXO_GUARD_SANDBOX", "IMAHUB_GUARD_SANDBOX", "GUARD_SANDBOX"} {
		if v := os.Getenv(k); v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") {
			return true
		}
	}
	// 2) Termux / proot 环境变量特征
	for _, k := range []string{"TERMUX_VERSION", "TERMUX_MAIN_PACKAGE_FORMAT", "PROOT_TMP_DIR", "PROOT_LOADER"} {
		if os.Getenv(k) != "" {
			return true
		}
	}
	if strings.Contains(strings.ToLower(os.Getenv("PREFIX")), "com.termux") {
		return true
	}
	ld := strings.ToLower(os.Getenv("LD_PRELOAD"))
	if strings.Contains(ld, "proot") || strings.Contains(ld, "libproot") || strings.Contains(ld, "termux") {
		return true
	}

	// 3) tracer 进程命令行/进程名特征
	if pid > 0 {
		for _, path := range []string{
			"/proc/" + strconv.Itoa(pid) + "/cmdline",
			"/proc/" + strconv.Itoa(pid) + "/comm",
		} {
			if b, err := os.ReadFile(path); err == nil {
				s := strings.ToLower(string(b))
				for _, kw := range []string{"proot", "termux", "qemu", "box64", "blink", "libproot", "sysbox"} {
					if strings.Contains(s, kw) {
						return true
					}
				}
			}
		}
	}
	return false
}

// AntiDebug 检测是否被 ptrace 跟踪（Linux）。返回 TracerPid，0 表示未检测到。
// proot/Termux 等容器用 ptrace 做路径重定向，会被识别并放行，避免防伪误报。
// 非 Linux 平台返回 0（不阻断运行）。这是"提高逆向门槛"的一环，不是绝对防护。
func AntiDebug() int {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "TracerPid:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				n, _ := strconv.Atoi(fields[1])
				if n != 0 && sandboxTracer(n) {
					return 0
				}
				return n
			}
		}
	}
	return 0
}
