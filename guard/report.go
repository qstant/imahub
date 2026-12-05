package guard

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Text 人读版报告。
func (r Report) Text() string {
	var b strings.Builder
	b.WriteString("imahub 防伪验证报告 · " + GuardVersion + "\n")
	b.WriteString("════════════════════════════════════════════\n")
	b.WriteString(fmt.Sprintf("  结论      : %s\n", r.Status))
	b.WriteString(fmt.Sprintf("  说明      : %s\n", r.Reason))
	b.WriteString(fmt.Sprintf("  可执行文件: %s\n", r.Path))
	b.WriteString(fmt.Sprintf("  当前哈希  : %s\n", r.SHA256))
	b.WriteString(fmt.Sprintf("  官方哈希  : %s\n", r.Expected))
	b.WriteString(fmt.Sprintf("  文件大小  : %d 字节\n", r.Size))
	b.WriteString(fmt.Sprintf("  版本/构建 : %s / %s\n", r.Version, r.BuildID))
	b.WriteString(fmt.Sprintf("  防伪码    : %s\n", r.Code))
	b.WriteString(fmt.Sprintf("  调试器    : %s\n", tracerText(r.Traced)))
	b.WriteString("════════════════════════════════════════════\n")
	b.WriteString("说明：防伪体系用于抬高逆向/篡改门槛，并非绝对不可破解；请只从官方渠道获取并核对防伪码。\n")
	return b.String()
}

// JSON 机器读版报告。
func (r Report) JSON() string {
	b, _ := json.MarshalIndent(r, "", "  ")
	return string(b)
}

func tracerText(n int) string {
	if n == 0 {
		return "未检测到"
	}
	return fmt.Sprintf("检测到 TracerPid=%d", n)
}
