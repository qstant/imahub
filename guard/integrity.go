package guard

import "strings"

// Report 统一验证报告（Text 给人读，JSON 给机器读）。
type Report struct {
	OK       bool   `json:"ok"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256_current"`
	Expected string `json:"sha256_expected"`
	Size     int64  `json:"size"`
	Version  string `json:"version"`
	BuildID  string `json:"build_id"`
	Code     string `json:"code"`
	Traced   int    `json:"tracer_pid"`
}

// Verify 执行完整防伪校验，返回结构化报告。
// 顺序：读自身哈希 → 读侧车 → 验签 → 比哈希/大小 → 查调试器。
func Verify() Report {
	r := Report{Path: SelfPath()}
	if r.Path == "" {
		r.Status, r.Reason = "SELF_PATH_FAIL", "无法定位自身路径"
		return r
	}
	sha, n, err := HashFile(r.Path)
	if err != nil {
		r.Status, r.Reason = "READ_FAIL", "无法读取自身: "+err.Error()
		return r
	}
	r.SHA256, r.Size = sha, n
	r.Traced = AntiDebug()

	s, err := LoadSig(r.Path)
	if err != nil {
		r.Status, r.Reason = "UNSIGNED", "缺少/损坏防伪签名文件（"+err.Error()+"）"
		return r
	}
	r.Version, r.BuildID = s.Version, s.BuildID
	r.Expected = strings.ToLower(s.BinSHA256)
	r.Code = Code(s.Version, r.Expected, s.Signature)

	if !VerifySignature(s) {
		r.Status, r.Reason = "BAD_SIGNATURE", "防伪签名验签失败（签名文件被篡改或伪造，无私钥无法伪造）"
		return r
	}
	if sha != r.Expected || n != s.BinSize {
		r.Status, r.Reason = "TAMPERED", "二进制哈希与官方签名不符（文件被修改/植入恶意代码）"
		return r
	}
	if r.Traced != 0 {
		r.Status, r.Reason = "DEBUGGED", "检测到调试器跟踪（TracerPid≠0）"
		return r
	}
	r.OK, r.Status = true, "GENUINE"
	r.Reason = "正品：签名有效，哈希一致，未检测到调试器"
	return r
}
