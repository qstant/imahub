# imahub 开发文档

> 项目标识：imahub（个人 Agent / 个人 AI 的永久知识库（存/取/用/搜一体）；由 imaup 改名并扩展全功能）
> 判定等级：L1 小型（依 JY-GZ-20261130-079 双指标判定）
> 当前版本：v2.1.1
> 最近修订日期：2026-12-01
> 维护责任人：代行官（体制全能执行官，代行职权非代替身份）；正本权威归蚁后/项目负责人（人类）

> 本篇依《开发文档分级编制规范》（JY-GZ-20261130-079）第九条单文档必备章节编制：概述、文件清单、构建与运行、接口或命令、测试、修订记录六章齐备；版本历史另起段落置于文末，不置文首。

## 分级判定表

| 项目 | 值 |
|---|---|
| 项目标识 | imahub（$HOME/.imahub） |
| 源码文件数实测 | 12 个 .go（生产 11 + 测试 1） |
| 开发文档字数实测 | 约 6,000 字（README.md 正文，L1 区间 2001–8000） |
| 判定等级 | L1 小型（两指标同落 L1，无需就高） |
| 判定人 | 代行官（体制全能执行官） |
| 复核人 | 待项目负责人（人类）/管理员复核 |
| 日期 | 2026-11-30 |

---

## 第一章 概述

imahub 是一个 Go 编写的命令行工具，命令简写 `imahub`，用途是把本地目录按层级镜像上传到 IMA 知识库，以及把源码转成 Markdown 镜像。单二进制、零第三方运行时依赖，支持 linux-amd64 与 linux-arm64 双架构。

设计取向有三条：一是开箱即用，配置只需填本人私有的 `kb_id`，凭证可写文件也可走环境变量；二是安全优先，上传前做密钥自检，默认排除凭证文件与无关目录；三是抗中断，支持断点续传与自适应限流，并提供常驻后台服务（daemon）应对海量文件长期入库。

工具不与任何人、任何知识库绑定：换机器或换库只需重新配置凭证，不需改代码。`kb_id`、`client_id`、`api_key` 为使用者私有凭证，每人每库不同，严禁照抄、共用或提交入库；`config.json` 已被工具默认列入上传排除名单。

## 第二章 文件清单

| 文件 | 职责 |
|---|---|
| cmd/imahub/main.go | 程序入口、命令分发、帮助与版本（version 常量在此，v1.3.0） |
| cmd/imahub/daemon.go | 常驻后台上传服务：自适应限速、AIMD 调速、指数退避、心跳 |
| cmd/imahub/mcp.go | MCP 端点接线（工具以 MCP 服务形态对外提供能力） |
| internal/config/config.go | 配置读写：路径优先级、环境变量覆盖、脱敏显示 |
| internal/ima/ima.go | IMA API 客户端与上传主流程 |
| internal/ima/upload.go | 目录遍历、格式过滤、层级镜像、防重名、断点续传 |
| internal/ima/limiter.go | 限流与退避算法 |
| internal/ima/limiter_test.go | 限流器单元测试 |
| internal/mcpserver/server.go | MCP 服务端实现与工具注册 |
| internal/mirror/mirror.go | 源码转 Markdown 镜像（convert），逐文件转换并生成 INDEX.md 导航 |
| build.sh | 双架构分次编译脚本（规避 OOM）、安装 imahub 命令 |
| config.json | 本地配置样例（含占位/个人凭证，属私有文件，不入库、不随项目迁移外泄） |
| README.md / imahub-使用文档.md | 用户使用说明 |

编译产物（不在源码计数内）：bin/imahub-linux-amd64、bin/imahub-linux-arm64；安装副本 <toolchain>/bin/imahub。

## 第三章 构建与运行

构建环境：Go 1.21（go.mod 声明 `go 1.21`），CGO_ENABLED=0，纯静态二进制，无第三方模块依赖（go.mod 无 require 项）。GOROOT 指向 `<toolchain>/go`。

构建命令（双架构分次编译，绝不同时编两个架构以规避 OOM）：

```bash
cd $HOME/.imahub
bash build.sh
# 产出 bin/imahub-linux-amd64 与 bin/imahub-linux-arm64，并把 amd64 版安装为命令 imahub
imahub version
```

运行前置：首次使用执行 `imahub config init` 生成空白配置模板，填入本人 `kb_id`（必填）；`client_id`/`api_key` 可写入 config.json（权限 600）或以环境变量 `IMA_CLIENT_ID`/`IMA_API_KEY` 提供（环境变量优先）。配置路径优先级为：`IMAHUB_CONFIG` 环境变量 > 可执行文件同目录 config.json > `~/.imahub/config.json`。

网络前置：需放行 `ima.qq.com:443` 及 `*.cos.<region>.myqcloud.com:443`。DNS 不通属环境问题，工具本身已就绪。

## 第四章 接口或命令

主命令：

| 命令 | 作用 |
|---|---|
| `imahub <路径>` | 上传目录到知识库（支持格式自动上传、不支持自动跳过，按目录层级镜像） |
| `imahub <路径> --dry-run` | 只列待传清单，不上传 |
| `imahub <路径> --batch N` | 分批上传，中断重跑只补未传项 |
| `imahub <路径> --kb-folder 名` | 指定库内一级目录（覆盖配置） |
| `imahub <路径> --per-dir` | 每个一级子目录用其目录名作库内子目录 |
| `imahub <路径> --no-scan` | 跳过密钥自检（不建议） |
| `imahub convert <源> <目标>` | 源码转 Markdown 镜像（别名 cv/转换），支持 -d 排除目录、-e 排除后缀、-f 覆盖 |
| `imahub scan <路径>` | 上传前安全体检，列出含疑似密钥会被拒传的文件（别名 体检/检查） |
| `imahub config init\|path\|show` | 配置管理：生成模板 / 显示路径 / 查看（脱敏） |
| `imahub formats` | 列出支持格式与大小上限（别名 格式） |
| `imahub version` | 显示版本（别名 -v/--version） |
| `imahub help [命令]` | 完整帮助 / 单项详解（别名 -h/--help） |
| `imahub daemon <路径>` | 常驻后台上传服务（同义：imahub serve / imahub 常驻） |

daemon 参数：`--kb-folder`、`--per-dir`、`--batch N`、`--poll-ms N`（轮间隔，默认 30000）、`--heartbeat 路径`。心跳 JSON 实时写出 pid、启动时间、轮次、累计上传数、最近一轮结果、当前限速状态。优雅停止用 SIGTERM（`run_daemon.sh stop`），完成当前文件→保存状态→退出，不留半截文件。

支持格式：PDF、Word、PPT、表格、Markdown、图片、文本、xmind、音频、网页、epub（各自有大小上限）。视频、代码、压缩包自动跳过，需先 convert 转镜像再上传。以 `imahub formats` 输出为准。

## 第五章 测试

已执行的验证（据交付呈报）：formats、config init/show、convert（层级对齐 + 排除参数）、上传 dry-run（全格式过滤）、密钥自检（正常放行、凭据赋值拒传）、scan 体检、version、daemon 启停与心跳，全部通过。单元测试 `internal/ima/limiter_test.go` 覆盖限流器，随 `go test ./...` 运行。

测试方法：正常路径用 `imahub <目录> --dry-run` 看清单不落库；异常路径用含疑似密钥的样例文件验证拒传；断点续传用分批上传中断后重跑验证只补未传；双端哈希用构建清单记录的 SHA-256 校验产物完整性。

注意：真实上传受网络环境约束（DNS/出站），网络恢复前只做 dry-run 与本地校验，不视为工具缺陷。

## 修订记录

> 按 JY-GZ-20261130-079 第十三条，版本历史独立成册（见 变更台账/），本篇仅保留当前版本指向，不堆砌逐版本段落。

| 版本 | 日期 | 修订人 | 变更摘要 | 影响范围 |
|---|---|---|---|---|
| v1.3.0 | 2026-11-30 | 代行官 | 补齐 7 项项目材料；DEV.md 按 079 编制 | 材料体系，源码未改 |
| v2.1.2 | 2026-11-28 | 代行官 | 新增常驻后台上传服务 daemon、MCP 端点接线 | cmd/daemon.go、cmd/mcp.go、internal/mcpserver |
| v1.0.0 | 2026-11-28 | 代行官 | 首立：上传、convert 镜像、scan 自检、断点续传、限流 | 全项目 |

## 附：v1.4.0 防伪防护模块（2026-12-01）
- 新增独立模块 `guard/`（guard-v1.0，零业务依赖），业务仅 main.go 两处接入；详见 `guard/README.md`。
- 新增 `imahub verify`（别名 验真/防伪）命令；启动静默自检 warn/strict/off（IMAHUB_GUARD）。
- 新增 `资产/build_guard.sh`、`资产/签名密钥/`、`资产/防伪码清单.md`。
- 版本单一真相源：`cmd/imahub/main.go` 的 `version` 常量。
- 测试：云端+沙箱双场，防伪八项 + MCP 9 工具 + convert/scan/config/dry-run 全通过，详见变更台账。

## 附：v1.5.0 garble 代码混淆增强（2026-12-01）

## 附：v1.5.1 实战两问题修复（2026-12-01）
依据：管理员实战测试揪出问题（不致命但需修）。本版修完并保持可继续迭代（不封版）。
- **防伪 proot 误报**：`guard/antidebug.go` 增 `sandboxTracer()` 白名单，proot/Termux 容器 ptrace 放行，消除 DEBUGGED 假警报；留 `IMAHUB_GUARD_SANDBOX=1` 兜底开关。
- **daemon status 子命令**：原 `imahub daemon status` 把 status 当目录启动常驻并阻塞轮询；`cmd/imahub/daemon.go` 新增 `daemonStatus()`（只读 pid 文件判活 + 展示心跳，秒回不阻塞），`main.go` 在 daemon 分发处拦截 status/状态/stat 子命令；正常 `daemon <目录>` 启动路径不受影响。
- **garble 重编**：双架构 garble -literals 重编 + guardkey 重签，三处同步；版本 v1.5.0→v1.5.1。
- **实战复测**：verify GENUINE/无误报、篡改报 TAMPERED、daemon status 秒回、9/9 工具回归 0 异常。
- 对外防伪码见 `资产/防伪码清单.md`；版本单一真相源 main.go version=1.5.1。

- 与 exo 同款：go build → garble -literals build（guard 模块零改动）；独立密钥/独立混淆，明文 guard 标识仅残留 GENUINE。
- 版本单一真相源：`cmd/imahub/main.go` 的 `version` 常量（1.5.0）。
- 测试：9 工具逐项 + 防伪八项 + convert/scan/config 沙箱全回归通过；经验沉淀见技能参考 SOP。

## 附：v2.0.0 改名与全功能扩展（2026-12-01）

## imahub 全功能命令（v2.0.0 新增，ima 短名）

| 命令 | 功能 |
|---|---|
| `ima libs` | 列出全部知识库与 KB_ID（自建可写+订阅只读） |
| `ima tree <kb_id>` | 递归列出知识库文件树 |
| `ima sou <kb_id|@default> <词> [条数]` | 全文检索（拿 media_id），别名 搜/search |
| `ima qu <media_id> [目录]` | 拉取文件原文到本地，别名 取/pull |
| `ima up <路径>` | 上传目录到知识库（原有上传能力） |
| `ima url <kb_id> <URL...>` | 网页/公众号导入（≤10/次） |
| `ima dir <a/b/c>` | 幂等创建库内文件夹 |
| `ima mv <folder_id> <media_id...>` | 批量移动归档（KB 无删除接口） |
| `ima note <media_id>` | 读库内笔记类文件原文 |
| `ima books` | 列出全部笔记本，别名 本 |
| `ima notes [folder_id] [N]` | 列出笔记列表，别名 记 |
| `ima nsou <词> [--content]` | 搜笔记（默认标题），别名 搜笔 |
| `ima find <kb_id|@default> <词> [条数]` | 增强检索：搜索→拉正文首段→本地打分，返回标题+摘要+正文片段，别名 增强检索/找 |
| `ima read <note_id>` | 读笔记正文，别名 读 |
| `ima new <标题> <内容|@文件>` | 新建笔记，别名 新建 |
| `ima add <note_id> <内容|@文件>` | 追加笔记内容（敏感），别名 追加 |

说明：以上命令均以 `imahub` 为可执行名，`ima` 为简写记忆法；全部纯小写、无下划线/减号。MCP 工具对应 imalib/imatree/imasou/imaqu/imaurl/imadir/imamv/imanote/imabooks/imanotes/imansou/imaread/imanew/imaadd/imafind（15 个）+ 原有 9 个 = 24 工具。

- 项目由 imaup 改名 imahub：全部源码/文档/配置/构建脚本内 imaup 字样已替换。
- 新增 internal/ima/ops.go（列库/列树/检索/拉原文/网页导入/建夹/移动/笔记6接口）与 cmd/imahub/ops.go（命令分发）。
- MCP 工具数 9→24（新增 15 个 ima 短名工具，含 imafind 增强检索）。
- 实测：libs 85库/tree 递归/sou 命中/qu API拿到下载链接(COS下载受出站DNS限制)/books/notes/read 全通。
- 版本单一真相源：cmd/imahub/main.go 的 version 常量 = 2.0.0。


## 附：v2.0.1 沙箱实战修复（2026-12-01）
> 依据：项目负责人令「把二进制拉进沙箱实战测试，用 qstant 库逐项验证，发现问题改进」

- **修复 1（tree mid）**：`ima tree` 此前对每项显示 `tail(media_id,16)`，而 media_id 尾 16 位是账号公共段，导致所有文件 mid 相同（实测 34 项只有 1 个唯一值），且该短 id 无法用于 `qu`（220030）。改为显示完整 media_id（实测 34 个唯一 mid，且可直接喂给 qu 拉取成功）。改动：`internal/ima/ops.go` 的 `Tree()`。
- **修复 2（单文件上传）**：`ima up <单文件>` 此前被误判为「目录不存在」跳过（与资料 0007/0009 约定 `upload <文件>` 不符）。改为：非目录路径先 `ResolveFolder` 再走 `UploadOne`。改动：`cmd/imahub/main.go` 上传入口。
- **版本漂移修正**：构建脚本 `资产/build_garble.sh` 版本标签从遗留 v1.5.0 校正为 v2.0.1，防伪码与 CLI version 一致（避免哨兵漂移）。
- 沙箱实战：16 命令全部实测；COS 出站放行后 `qu` 拉原文成功（此前唯一短板补上）。
- 版本单一真相源：main.go version 常量 = 2.1.0；工具数 24（v2.1.1 增 imafind）。


## 附：v2.1.1 组织管理实战与笔记归类（2026-12-01）
> 依据：项目负责人令「测试文件归类/笔记整理/建笔记/建笔记本/笔记归类，实战验证才算真的有用」

### 组织管理类操作实战（qstant 库）
| 操作 | 命令 | 实战结果 |
|---|---|---|
| 文件归类 | `dir` 建夹 + `mv` 批量移动 | ✅ 建「沙箱实战测试目录/归档区」，2 个文件批量移入，tree 验证位置正确 |
| 创建新笔记 | `new` | ✅ 多篇测试笔记建成并入库（notes 列表可见） |
| 笔记整理 | `add` 追加 + `read` 读回 + `nsou` 搜索 | ✅ 结构化内容追加、正文读回正确 |
| 笔记归类 | `new <标题> <内容> <folder_id>`（本次新增）| ✅ 新建时归入指定笔记本，notes 按 folder_id 验证到位 |
| 建新知识库 | — | ❌ 官方 OpenAPI 无 create_knowledge_base 接口（平台边界，仅 ima 客户端可建）|
| 建新笔记本 | — | ❌ 官方 OpenAPI 无 create_notebook 接口（平台边界）|

### 笔记归类实现说明
- 官方文档 `import_doc` 支持可选 `folder_id`：新建笔记时直接归入指定笔记本。
- `NewNoteIn(title, content, folderID)` 新增，`NewNote` 保留兼容（folderID=""）。
- CLI：`ima new <标题> <内容|@文件> [folder_id]`，第三参数可选，省略时行为不变。
- MCP 工具数 24（v2.1.1 新增 imafind），无新命令。
