// Package guard —— imahub 独立防伪防护模块（guard-v1.0）
//
// 设计约束（项目负责人 v3.28 令）：
//   1. 本包不 import 项目任何业务文件；业务文件可以 import 本包，反之绝不。
//   2. 功能升级只改 main/*.go，本模块保持稳定，长期不再改动。
//   3. 对外唯一入口：StartupCheck() / Verify() / Report.Text() / Report.JSON()。
//
// 防伪模型（提高破解门槛，非绝对不可破解——与项目负责人口径一致）：
//   - 构建期生成 Ed25519 密钥对；私钥留构建侧，公钥混淆后编译进本包。
//   - 每个发布二进制附一份同目录 <bin>.sig.json 侧车：官方哈希+大小+签名。
//   - 运行时算自身 SHA256 与侧车比对，并用内置公钥验签侧车。
//     改二进制 → 哈希不符；改侧车 → 验签失败（无私钥伪造不了）。
//   - 反调试 ptrace 检测 + 启动静默自检 + verify 显式报告 + 防伪码对外晒。
package guard

import (
	"fmt"
	"os"
	"strings"
)

// 构建期由 ldflags 注入（-X imahub/guard.BuildVersion=...）；不注入也能编译。
var (
	BuildVersion = "unset"
	BuildTime    = "unset"
	BuildID      = "unset"
)

// GuardVersion 模块自身版本——升级 imahub 功能时此值不变，证明模块未被动过。
const GuardVersion = "guard-v1.0"

// StartupCheck 启动静默自检。默认 warn（只警告不拦截）；
// IMAHUB_GUARD=strict 拒绝运行（exit 78）；EXO_GUARD=off 跳过（开发调试用）。
// 警告一律走 stderr，绝不污染 MCP stdio 的 stdout JSON-RPC 帧。
func StartupCheck() {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("IMAHUB_GUARD")))
	if mode == "off" {
		return
	}
	r := Verify()
	if r.OK {
		return
	}
	fmt.Fprintln(os.Stderr, "⚠ imahub 防伪自检未通过："+r.Reason)
	fmt.Fprintln(os.Stderr, "  防伪码="+r.Code+"  ｜ 运行 `imahub verify` 查看完整报告")
	if mode == "strict" {
		fmt.Fprintln(os.Stderr, "IMAHUB_GUARD=strict：拒绝运行（退出码 78）")
		os.Exit(78)
	}
}
