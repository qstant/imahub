// guardkey —— imahub 防伪体系的构建期工具（不随发布产物分发）。
//
//   guardkey -init  -keydir <dir> -pubout <guard/pubkey.go>  生成密钥对并覆盖公钥源码
//   guardkey -sign  -key <dir>/private.hex -bin <binary> \
//                  -version v3.28 -buildtime ... -buildid ...   生成 <binary>.sig.json
//
// 私钥只存在构建侧 keydir，权限 0600；公开发布只带公钥与 sidecar。
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"imahub/guard"
)

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "guardkey:", err)
		os.Exit(1)
	}
}

func main() {
	initMode := flag.Bool("init", false, "生成 Ed25519 密钥对")
	signMode := flag.Bool("sign", false, "为二进制生成签名侧车")
	keyDir := flag.String("keydir", "", "密钥目录")
	pubOut := flag.String("pubout", "", "公钥源码输出路径（guard/pubkey.go）")
	keyFile := flag.String("key", "", "私钥 hex 文件")
	bin := flag.String("bin", "", "待签名二进制")
	version := flag.String("version", "", "版本号")
	buildTime := flag.String("buildtime", "", "构建时间")
	buildID := flag.String("buildid", "", "构建号")
	flag.Parse()

	switch {
	case *initMode:
		doInit(*keyDir, *pubOut)
	case *signMode:
		doSign(*keyFile, *bin, *version, *buildTime, *buildID)
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func doInit(dir, pubOut string) {
	if dir == "" || pubOut == "" {
		die(fmt.Errorf("-init 需要 -keydir 与 -pubout"))
	}
	die(os.MkdirAll(dir, 0700))
	prvPath := filepath.Join(dir, "private.hex")
	pubPath := filepath.Join(dir, "public.hex")
	if _, err := os.Stat(prvPath); err == nil {
		die(fmt.Errorf("私钥已存在，拒绝覆盖：%s（如需轮换请先人工归档）", prvPath))
	}
	pub, prv, err := ed25519.GenerateKey(rand.Reader)
	die(err)
	die(os.WriteFile(prvPath, []byte(hex.EncodeToString(prv)+"\n"), 0600))
	die(os.WriteFile(pubPath, []byte(hex.EncodeToString(pub)+"\n"), 0644))

	var b strings.Builder
	b.WriteString("package guard\n\n")
	b.WriteString("// 本文件由 guardkey -init 自动生成，请勿手工编辑。\n")
	b.WriteString("// 公钥 32 字节 XOR 0xA7 混淆存储；轮换密钥后需重编并全量重签。\n")
	b.WriteString("var pubObf = [32]byte{\n")
	for i := 0; i < 32; i += 8 {
		b.WriteString("\t")
		for j := i; j < i+8; j++ {
			b.WriteString(fmt.Sprintf("0x%02X, ", pub[j]^0xA7))
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	die(os.WriteFile(pubOut, []byte(b.String()), 0644))
	fmt.Println("KEYGEN_OK private=" + prvPath + " public=" + pubPath + " pubout=" + pubOut)
}

func doSign(keyFile, bin, version, buildTime, buildID string) {
	if keyFile == "" || bin == "" || version == "" || buildID == "" {
		die(fmt.Errorf("-sign 需要 -key -bin -version -buildid（-buildtime 可空）"))
	}
	kh, err := os.ReadFile(keyFile)
	die(err)
	keyBytes, err := hex.DecodeString(strings.TrimSpace(string(kh)))
	die(err)
	if len(keyBytes) != ed25519.PrivateKeySize {
		die(fmt.Errorf("私钥长度异常：%d", len(keyBytes)))
	}
	prv := ed25519.PrivateKey(keyBytes)

	f, err := os.Open(bin)
	die(err)
	h := sha256.New()
	n, err := io.Copy(h, f)
	die(err)
	f.Close()
	sha := hex.EncodeToString(h.Sum(nil))

	s := &guard.SigFile{
		Schema:    guard.Schema,
		Version:   version,
		BuildTime: buildTime,
		BuildID:   buildID,
		BinSHA256: sha,
		BinSize:   n,
		GuardVer:  guard.GuardVersion,
	}
	sig := ed25519.Sign(prv, guard.Payload(s))
	s.Signature = base64.StdEncoding.EncodeToString(sig)

	out, err := json.MarshalIndent(s, "", "  ")
	die(err)
	out = append(out, '\n')
	sigPath := bin + ".sig.json"
	die(os.WriteFile(sigPath, out, 0644))
	fmt.Printf("SIGNED_OK bin=%s sha256=%s size=%d code=%s sidecar=%s\n",
		bin, sha, n, guard.Code(version, sha, s.Signature), sigPath)
}
