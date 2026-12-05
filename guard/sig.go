package guard

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Schema 签名文件格式标记——验签时强校验，防止旧版/异种签名混入。
const Schema = "imahub-guard-v1"

const pubXor byte = 0xA7

// PublicKey 还原混淆后的 32 字节公钥。
func PublicKey() ed25519.PublicKey {
	b := make([]byte, 32)
	for i := 0; i < 32; i++ {
		b[i] = pubObf[i] ^ pubXor
	}
	return ed25519.PublicKey(b)
}

// SigFile 签名侧车文件结构（与二进制同名 .sig.json，随发布一起分发）。
type SigFile struct {
	Schema    string `json:"schema"`
	Version   string `json:"version"`
	BuildTime string `json:"build_time"`
	BuildID   string `json:"build_id"`
	BinSHA256 string `json:"bin_sha256"`
	BinSize   int64  `json:"bin_size"`
	Signature string `json:"signature"` // base64(ed25519.Sign(payload))
	GuardVer  string `json:"guard_ver"`
}

// Payload 返回被签名的规范串（构建工具与验签方共用，单一真相源）。
// 注意：任何字段顺序变更都会改变签名，必须同步重签全部产物。
func Payload(s *SigFile) []byte {
	return []byte(strings.Join([]string{
		s.Schema, s.Version, s.BuildTime, s.BuildID,
		strings.ToLower(s.BinSHA256), strconv.FormatInt(s.BinSize, 10),
	}, "\n"))
}

// VerifySignature 用内置公钥验签侧车文件。
func VerifySignature(s *SigFile) bool {
	sig, err := base64.StdEncoding.DecodeString(s.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(PublicKey(), Payload(s), sig)
}

// LoadSig 读取并解析侧车文件，强制 schema 校验。
func LoadSig(bin string) (*SigFile, error) {
	b, err := os.ReadFile(SidecarPath(bin))
	if err != nil {
		return nil, err
	}
	var s SigFile
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	if s.Schema != Schema {
		return nil, fmt.Errorf("签名文件 schema 不符（期望 %s）", Schema)
	}
	return &s, nil
}
