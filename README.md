# imahub

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT) [![Release](https://img.shields.io/github/v/release/qstant/imahub)](https://github.com/qstant/imahub/releases) [![Go](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go)](https://go.dev/) [![Platform](https://img.shields.io/badge/platform-linux%20amd64%20%7C%20arm64-lightgrey)](https://github.com/qstant/imahub)


> Go 编写，单二进制、零运行时依赖；支持 linux-amd64 / linux-arm64。
> 命令简写 `imahub`。用途：为个人 Agent / 个人 AI 打造的云端永久知识库——存/取/用/搜一体，数据留在云上、不在临时沙箱。v2.0.0 起由 imaup 改名并扩展全功能；v2.0.1 经沙箱实战修复 tree mid 与单文件上传；v2.1.1 补笔记归类并实战验证组织管理全操作。

---

## 目录

1. [先看这里：配置是你个人的](#一先看这里配置是你个人的)
2. [安装与编译](#二安装与编译)
3. [三步上手](#三三步上手)
4. [命令帮助（help）](#四命令帮助help)
5. [全部功能](#五全部功能)
6. [配置详解](#六配置详解)
7. [支持格式](#七支持格式)
8. [源码转 MD 镜像](#八源码转-md-镜像convert)
9. [安全机制](#九安全机制)
10. [常见问题](#十常见问题)

---

## 一、先看这里：配置是你个人的

**`kb_id` / `client_id` / `api_key` 是你个人的私有凭证——每个人不一样、每个知识库也不一样。**

- 这三个值**不能照抄别人、不能共用**：A 的凭证只能传 A 的知识库，B 必须自己申请、自己填自己的。
- `config init` 生成的只是**空白模板**（`kb_id` 是占位符 `ima_kb_XXXXXXXX`，凭证是提示文字），**必须由使用者本人填写自己的值**才能用。
- `kb_id` 在你自己的 IMA 知识库页面获取（形如 `ima_kb_` 开头）。
- 凭证可以写进 `config.json`（权限 600），也可以用环境变量 `IMA_KB_ID` / `IMA_CLIENT_ID` / `IMA_API_KEY` 提供（**环境变量优先**，适合不想落盘密钥的场景）。
- 查看当前配置用 `imahub config show`，凭证会自动脱敏，不会完整回显。

> ⚠️ 密钥零外泄红线：不要把填好的 `config.json` 发给别人、不要提交到代码库、不要上传到知识库（工具默认已把 `config.json` 列入上传排除名单）。

---

## 二、安装与编译

```bash
# 已编译好的二进制（二选一，按机器架构）
bin/imahub-linux-amd64   # x86_64 服务器
bin/imahub-linux-arm64   # ARM 机器

# 从头编译（在项目根目录）
bash build.sh
# 产出 bin/imahub-linux-amd64 与 bin/imahub-linux-arm64，并把 amd64 版安装为命令 imahub

# 安装后验证
imahub version
```

二进制位于仓库 `bin/` 目录，可自行将其加入 PATH。帮助里同时支持中文别名（`转换`、`格式`、`体检`）。

---

## 三、三步上手

```bash
# 1. 首次使用：生成个人配置模板，填入你自己的 kb_id / client_id / api_key
imahub config init

# 2. 先干跑，看看会传哪些文件（不上传，强烈建议）
imahub /你的目录 --dry-run

# 3. 确认无误后正式上传（按目录层级镜像，可断点续传）
imahub /你的目录
```

常用增强：

```bash
imahub /你的目录 --batch 100          # 分批上传；中断后再跑同命令自动续传
imahub /你的目录 --kb-folder 资料库    # 指定库内一级目录
imahub /你的目录 --per-dir            # 每个一级子目录用其目录名作库内目录
```

---

## 四、命令帮助（help）

**任何时候不知道怎么用，直接敲 `imahub help`——完整系统帮助，一看就懂。**

```bash
imahub              # 不带参数：显示完整帮助
imahub help         # 同上（别名 -h / --help）
imahub help upload  # 查看"上传"单项详解
imahub help convert # 查看"源码转镜像"单项详解
imahub help scan    # 查看"安全体检"单项详解
imahub help config  # 查看"配置管理"单项详解
```

`imahub help` 分六块呈现：**三步上手 / 全部命令 / 配置说明（强调凭证个人私有）/ 安全机制 / 示例**。单项 `help <命令>` 给出该命令的全部选项和示例。

---

## 五、全部功能

| 命令 | 作用 |
|---|---|
| `imahub <路径>` | 上传目录到知识库（支持格式自动传，不支持自动跳过，按目录层级镜像） |
| `imahub <路径> --dry-run` | 只列待传清单，不上传 |
| `imahub <路径> --batch N` | 分批上传（断点续传） |
| `imahub <路径> --kb-folder 前缀` | 指定库内一级目录（覆盖配置） |
| `imahub <路径> --per-dir` | 每个一级子目录用其目录名作库内子目录 |
| `imahub convert <源> <目标>` | 源码转 MD 镜像（别名 `cv` / `转换`） |
| `imahub scan <路径>` | 上传前安全体检（别名 `体检` / `检查`） |
| `imahub config init\|path\|show` | 配置：生成模板 / 显示路径 / 查看（脱敏） |
| `imahub formats` | 列出支持的全部格式与大小上限（别名 `格式`） |
| `imahub version` | 显示版本（别名 `-v` / `--version`） |
| `imahub help [命令]` | 完整帮助 / 单项详解（别名 `-h` / `--help`） |

**上传命令的六个选项**：

| 选项 | 说明 |
|---|---|
| `--dry-run` | 只列清单，不上传 |
| `--batch N` | 本轮最多传 N 个，再跑续传 |
| `--kb-folder 名` | 库内一级目录（覆盖配置） |
| `--per-dir` | 每个一级子目录用其目录名作库内目录 |
| `--no-scan` | 跳过密钥自检（不建议） |

---

## 六、配置详解

`config.json` 示例（**尖括号/占位值都要换成你自己的**）：

```json
{
  "kb_id": "ima_kb_XXXXXXXX",
  "client_id": "你的ClientID（或设环境变量 IMA_CLIENT_ID）",
  "api_key": "你的APIKey（或设 IMA_API_KEY）",
  "kb_folder": "",
  "state_dir": "~/.imahub/state",
  "throttle_ms": 250,
  "exclude_dirs": [".git", ".svn", ".cache", "node_modules", "__pycache__", "回收站", "vendor"],
  "exclude_files": ["config.json"],
  "mirror_exclude_dirs": [".git", ".svn", "node_modules", "__pycache__", "回收站", "vendor", "bin", "dist", "build"],
  "mirror_exclude_exts": ["pyc", "so", "o", "a", "exe", "dll", "zip", "tar", "gz", "db", "sqlite"]
}
```

- **必填只有 `kb_id`**；`client_id` / `api_key` 可写文件也可走环境变量（环境变量优先）。
- 配置路径优先级：`IMAHUB_CONFIG` 环境变量 > 可执行文件同目录 `config.json` > `~/.imahub/config.json`。
- `kb_folder`：库内一级目录前缀，留空则本地目录结构原样镜像到库根。
- `throttle_ms`：每次上传间隔毫秒（默认 250，用于限流）。
- `exclude_dirs` / `exclude_files`：上传时排除的目录名 / 文件名（回收站与 `config.json` 默认已排除）。
- `mirror_exclude_dirs` / `mirror_exclude_exts`：`convert` 转镜像时排除的目录 / 后缀。

---

## 七、支持格式

| 类型 | 后缀 | media_type | 单文件上限 |
|---|---|---|---|
| PDF | pdf | 1 | 200MB |
| Word | doc / docx | 3 | 200MB |
| PPT | ppt / pptx | 4 | 200MB |
| 表格 | xls / xlsx / csv | 5 | 10MB |
| Markdown | md / markdown | 7 | 10MB |
| 图片 | png / jpg / jpeg / webp | 9 | 30MB |
| 文本 | txt | 13 | 10MB |
| 思维导图 | xmind | 14 | 10MB |
| 音频 | mp3 / m4a / wav / aac | 15 | 200MB |
| 网页 | html / htm | 20 | 20MB |
| 电子书 | epub | 21 | 50MB |

**不支持（自动跳过）**：视频 mp4/avi/mov/mkv 等；代码 .py/.go/.js 与压缩包 .zip 等——先 `convert` 转成 MD 镜像再上传。用 `imahub formats` 随时查看。

---

## 八、源码转 MD 镜像（convert）

把项目源码逐文件转成 `.md`，目录层级与源码完全对齐，并为每个目录生成 `INDEX.md` 导航。IMA 不直接收代码文件，先转镜像再传。

```bash
# 基础转换
imahub convert ./projects/ant ./镜像输出

# 排除指定目录和后缀，得到干净镜像
imahub convert ./projects/ant ./镜像输出 \
  -d .git -d node_modules -d bin \
  -e json -e yaml

# 转换后直接上传镜像到库内子目录
imahub convert ./src ./镜像 && imahub ./镜像 --kb-folder 源码镜像
```

| 参数 | 说明 |
|---|---|
| `-d` / `--exclude-dir` | 排除目录名（可多次） |
| `-e` / `--exclude-ext` | 排除文件后缀（可多次） |
| `-f` / `--force` | 覆盖已有镜像文件 |

---

## 九、安全机制

- **密钥自检**：上传前扫描 `sk-` 前缀、私钥块、疑似凭据赋值、GLM 密钥前缀，命中即拒传并报告文件名与原因。`imahub scan <路径>` 可单独体检。
- **断点续传**：状态文件在 `state_dir`，中断重跑只补未传项；state 丢失时自动从知识库重建。
- **防重名**：上传前查重，重名自动加时间戳（IMA 无删除接口，避免检索随机命中）。
- **限流退避**：403/429 自适应冷却 3s→45s。
- **默认排除**：`config.json`、回收站点目录、各类点目录默认不上传，防止凭证与无关内容入库。

---

## 十、常见问题

**Q：敲 `imahub` 没反应？**
A：不带参数会显示完整帮助。若报命令不存在，检查 `工具区/bin` 是否在 PATH，或直接用全路径调用。

**Q：上传报"配置缺少 kb_id"？**
A：先用 `imahub config init` 生成模板，填入你自己的 `kb_id`（其余凭证可走环境变量）。

**Q：换了台机器/换了个知识库，要不要改工具？**
A：不用改代码。只需在目标机器重新 `config init` 并填那台机器、那个知识库对应的 `kb_id` / 凭证，或用环境变量覆盖。工具本身与任何人、任何库都不绑定。

**Q：文件被拒传，提示疑似密钥？**
A：该文件含疑似密钥内容。确认安全可加 `--no-scan` 强跳（不建议），或把该文件加入 `exclude_files`。

**Q：网络不通、ima.qq.com 解析失败？**
A：这是环境问题不是工具问题，需开通出站 DNS/网络（放行 `ima.qq.com:443` 及 `*.cos.<region>.myqcloud.com:443`）。工具已就绪，网络恢复即可上传。

---



---

## 常驻后台上传服务（daemon）— v2.1.2 新增

面向"大量文件、长期稳定入库"的场景。与普通 `imahub <路径>` 跑完一批就退出不同，
`daemon` 让进程**一直活着**：传完一轮自动等待下一轮，期间新增的文件会被自动发现并续传，
直到你主动发停止信号。全程**自适应限速、遇限流自动退避**，不与同一 API 的其他调用方硬碰。

### 为什么需要它
- 普通上传：一批传完进程就结束，海量文件要反复手动启动，容易中断、漏传。
- 常驻模式：进程不停、服务不断；每轮只补未传；被限流时主动降速冷静，而不是重试打爆 API 导致封禁。

### 启动
```bash
# 前台常驻（调试用，Ctrl+C 停止）
imahub daemon /你的目录 --kb-folder 我的资料 --poll-ms 60000

# 后台常驻（推荐，用随附的 run_daemon.sh 管理）
bash <toolchain>/ima上传工具/run_daemon.sh /你的目录 我的资料 start
bash <toolchain>/ima上传工具/run_daemon.sh /你的目录 我的资料 status
bash <toolchain>/ima上传工具/run_daemon.sh /你的目录 我的资料 stop
bash <toolchain>/ima上传工具/run_daemon.sh /你的目录 我的资料 restart
```
`imahub serve`、`imahub 常驻` 是 `imahub daemon` 的同义命令。

### 参数
| 参数 | 说明 |
|---|---|
| `--kb-folder 名` | 库内一级目录（覆盖 config.json） |
| `--per-dir` | 每个一级子目录用其目录名作库内子目录 |
| `--batch N` | 每轮最多传 N 个（控制单轮上传量，进一步降低冲击） |
| `--poll-ms N` | 每轮之间等待毫秒（默认 30000，最小 1000） |
| `--heartbeat 路径` | 心跳状态文件路径（默认 state_dir/heartbeat.json） |

### 自适应限速机制（核心）
1. **基础间隔 + 随机抖动**：每个文件之间按 `--poll` 无关的 `throttle_ms` 等待，并叠加 ±20% 抖动，
   避免整齐的定时请求被服务端识别为机器流量。
2. **AIMD 调速**：连续成功 5 次后间隔按 90% 递减（加性提速，向基础间隔收敛）；
   一旦限流或失败，立即乘性降速（×2），快速退让。
3. **指数退避**：命中 429/403/5xx 后，按 2s→4s→8s…（上限 2 分钟）冷静，
   期间阻塞等待，绝不硬重试；普通网络错误温和降速（×1.5）。
4. **失败不中断**：单个文件上传失败只记一笔、降速、继续下一个；
   本轮有失败时额外冷静几秒再进入下一轮，避免故障期持续冲击。
5. **断点续传**：状态实时落盘；进程重启、机器重启、优雅停止后再启动，都只补未传的。

### 优雅停止
```bash
# 方式一：run_daemon.sh stop（发 SIGTERM）
# 方式二：直接给进程发信号
kill -TERM <pid>
```
收到信号后：**完成当前文件 → 保存状态 → 退出**，不会留下半截文件；下次启动自动续传。

### 心跳监控
心跳 JSON 实时写出 pid / 启动时间 / 轮次 / 累计上传数 / 最近一轮结果 / 当前限速状态：
```bash
cat <toolchain>/ima上传工具/daemon_heartbeat.json
# 或用管理脚本
bash <toolchain>/ima上传工具/run_daemon.sh /你的目录 我的资料 status
```
进程异常退出后心跳文件停止刷新（updated_at 不再变化），据此可发现掉线。

### 配置项（config.json，个人按需调整）
| 字段 | 默认 | 含义 |
|---|---|---|
| `daemon_poll_ms` | 30000 | 每轮之间等待毫秒 |
| `daemon_min_ms` | 100 | 自适应间隔下限 |
| `daemon_max_ms` | 60000 | 自适应间隔上限 |
| `daemon_jitter` | 0.20 | 抖动比例（0~0.5） |
| `daemon_heartbeat` | `~/.imahub/state/heartbeat.json` | 心跳路径 |

> 提醒：kb_id / client_id / api_key 仍是你个人的私有凭证，每人每库不同，见上文【配置说明】。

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


## v2.0.1 修复记录（沙箱实战）
- `ima tree` 显示完整 media_id（此前尾 16 位重复且不可用于 qu）。
- `ima up <单文件>` 现可上传（此前误判目录不存在）。
- 沙箱 16 命令逐项实测通过；COS 放行后 qu 拉原文成功。


## v2.1.1 组织管理实战
- 文件归类：dir+mkdir 建夹 → mv 批量移动 → tree 验证。
- 笔记归类：`ima new <标题> <内容|@文件> <folder_id>` 新建即归入指定笔记本（folder_id 用 `ima books` 查）。
- 建新知识库/新笔记本：官方 OpenAPI 无对应接口（仅 ima 客户端可建），属平台边界非工具缺陷。

---

## 社区与治理

- [CHANGELOG](CHANGELOG.md) — 版本变更记录（Keep a Changelog / SemVer）
- [CONTRIBUTING](CONTRIBUTING.md) — 贡献与分支规范
- [SECURITY](SECURITY.md) — 安全策略与漏洞报告
- [CODE_OF_CONDUCT](CODE_OF_CONDUCT.md) — 行为准则
