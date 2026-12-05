# guard — imahub 独立防伪防护模块（guard-v1.0）

## 边界
- 本模块不 import 任何业务文件；业务 `*.go` 可 import 本模块，反向绝不。
- 功能升级/迭代不改本目录；只改业务源码与版本号，重跑 `资产/build_guard.sh` 即可。
- 对外接口：`StartupCheck()` / `Verify()` / `Report.Text()` / `Report.JSON()`。

## 文件
guard.go（启动自检 warn/strict/off）、hash.go（路径/SHA256/防伪码）、sig.go（混淆公钥/验签/Payload）、antidebug.go（ptrace 检测）、integrity.go（校验编排）、report.go（报告）、pubkey.go（工具生成，勿手改）、cmd/guardkey（构建期签名工具，不随发布）。

## 与 exo 模块的关系
代码同源，标识适配（schema `imahub-guard-v1`、环境变量 `IMAHUB_GUARD`、前缀 `IMAHUB`）；**密钥完全独立**，两个产品的签名互不通用。

## 改功能固定动作
1. `cmd/imahub/main.go` 的 version 常量改版本。
2. 跑 `资产/build_guard.sh`（重编双架构+重签侧车+三处同步）。
3. 更新 `资产/防伪码清单.md` 公示。
4. `guard/` 零改动。

## 密钥
私钥 `资产/签名密钥/private.hex`（0600，构建侧专属，绝不外发）；轮换需先归档旧私钥，`guardkey -init` 拒绝覆盖。
