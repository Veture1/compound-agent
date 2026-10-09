# Compound Agent — Veture1 Fork

面向 Claude Code、Codex 等 coding agent 的本地记忆与开发工作流工具。这个 fork 将 Compound 工作流与 **Matt Pocock 的全部 38 个 skills** 一起分发：在新项目里运行一次 setup 即可安装，不需要分别下载。

**安装源：<https://github.com/Veture1/compound-agent>。包含新功能的分支：`feature/native-codex`。请按下文从该分支构建，使用生成的二进制安装。**

## 给后续 agent 的安装约定

| 项目 | 使用方式 |
| --- | --- |
| 仓库 | `Veture1/compound-agent` |
| 功能分支 | `feature/native-codex`；不要假设默认 `main` 已包含该分支的实现 |
| 最低构建要求 | Git、Go **1.26.1+** |
| 安装命令 | 使用本 checkout 构建出的 `go/dist/ca` 或 `go/dist/ca.exe` 的绝对路径 |
| 目标目录 | 显式传入 `--repo-root`，指向要配置的新项目 |
| 完整 skills | 选择 `workflow` 或 `full`；`minimal` 不安装 skills |
| 成功标准 | 目标目录包含 6 个 Codex Compound skills 和 38 个带 `SOURCE.md` 的 Matt Pocock skills（选择 Codex 时） |

不要把 npm 包名、Go module 路径或旧文档里的上游地址当作这个 fork 的下载来源。`package.json` 目前仍保留上游的 `compound-agent` 包名和 `@syottos/*` 平台依赖；`scripts/postinstall.cjs` 仍从 `Nathandela/compound-agent` 下载预编译文件。

因此，**`npm/pnpm install compound-agent`、未指定二进制的 `npx ca`，以及通过 GitHub URL 安装本仓库的 npm wrapper，都不能保证运行到这个 fork 的新实现**。即使下载了正确的源码，wrapper 也会优先选择平台包或已有下载文件，再考虑本地 Go build。独立 fork 发布渠道尚待配置；当前推荐入口是源码构建。Go 构建命令中的 `github.com/nathandelacretaz/compound-agent` 是保留的 module 路径，不是下载仓库地址。

## 快速安装：Linux、macOS、WSL

把工具 checkout 放在你准备长期保留的位置，与需要配置的项目分开。setup 的 hooks 会记录本次运行的二进制绝对路径，因此安装后不要随意移动它。

### 1. 获取并构建这个 fork

```bash
git clone --branch feature/native-codex --single-branch https://github.com/Veture1/compound-agent.git
cd compound-agent

# 确认 origin、分支、Go 版本，再构建带版本信息的 CLI。
git remote get-url origin
git branch --show-current
git rev-parse --short HEAD
go version
CA_FORK_REVISION="$(git rev-parse --short HEAD)"
mkdir -p go/dist
(cd go && go build \
  -ldflags "-X github.com/nathandelacretaz/compound-agent/internal/build.Version=fork-$CA_FORK_REVISION -X github.com/nathandelacretaz/compound-agent/internal/build.Commit=$CA_FORK_REVISION" \
  -o dist/ca ./cmd/ca)

CA_FORK_ROOT="$(pwd)"
"$CA_FORK_ROOT/go/dist/ca" version
```

构建失败时先解决错误，不要继续执行 setup 或改用已有的全局 `ca`。

预期 `origin` 为 `https://github.com/Veture1/compound-agent.git`，分支为 `feature/native-codex`。请记录 `git rev-parse HEAD` 的完整提交号；需要复现时，用已验证的提交号检出并重新构建。

### 2. 给新项目一次安装

将路径替换为真实、已存在的项目目录：

```bash
CA_TARGET_REPO="/absolute/path/to/your-project"

"$CA_FORK_ROOT/go/dist/ca" setup \
  --repo-root "$CA_TARGET_REPO" \
  --harness claude,codex \
  --profile workflow
```

只使用 Codex 时，将 `--harness claude,codex` 改为 `--harness codex`；只使用 Claude Code 时改为 `--harness claude`。省略 `--harness` 默认安装 Claude 集成。

首次使用本地 skills 安装无需 Node、Rust、embedding 模型或单独的 Matt Pocock 下载。语义记忆功能的额外要求见下文。

### 3. 检查装到的是这个 fork

```bash
# Codex 的 Compound 工作流和 Matt Pocock skill。
test -f "$CA_TARGET_REPO/.agents/skills/compound-cook-it/SKILL.md"
test -f "$CA_TARGET_REPO/.agents/skills/grill-me/SKILL.md"
cat "$CA_TARGET_REPO/.agents/skills/grill-me/SOURCE.md"

# Codex 目录应有 38 个上游来源记录。
find "$CA_TARGET_REPO/.agents/skills" -name SOURCE.md -type f | wc -l

# 同时选择 Claude 时，它也应有一套 38 个来源记录。
find "$CA_TARGET_REPO/.claude/skills" -name SOURCE.md -type f | wc -l
```

在没有其他 `SOURCE.md` 的新项目里，每条计数命令应输出 `38`。来源记录应指向 `https://github.com/mattpocock/skills`，固定提交号为 `49dd158d1076134a641b33efb035946536778336`。同时检查 `.codex/hooks.json` 中的 `ca` 路径是否指向你构建的二进制。

如果看到的是上游旧版命令输出或缺少这些文件，请重新用上述绝对路径执行 setup。单看 `package.json` 的 `2.12.1` 不能辨识 fork；它仍是沿用的上游版本号。

## Windows 原生安装：PowerShell

安装 Git 和 Go 1.26.1+ 后，直接构建 `.exe`，无需 Make：

```powershell
git clone --branch feature/native-codex --single-branch https://github.com/Veture1/compound-agent.git
Set-Location compound-agent
git remote get-url origin
git branch --show-current
git rev-parse --short HEAD
go version

New-Item -ItemType Directory -Force go/dist | Out-Null
Push-Location go
go build -o dist/ca.exe ./cmd/ca
if ($LASTEXITCODE -ne 0) { throw "Go build failed; do not run an old binary." }
Pop-Location

$CaForkBinary = (Resolve-Path ./go/dist/ca.exe).Path
$CaTargetRepo = 'C:\path\to\your-project'
& $CaForkBinary setup --repo-root $CaTargetRepo --harness claude,codex --profile workflow

Get-Content (Join-Path $CaTargetRepo '.agents/skills/grill-me/SOURCE.md')
(Get-ChildItem (Join-Path $CaTargetRepo '.agents/skills') -Filter SOURCE.md -Recurse -File).Count
```

这条未注入版本信息的 `go build` 显示 `dev` 是正常的；用 checkout 的提交号和安装后的 `SOURCE.md` 检查来源。Windows 的 embedding daemon 支持与 CLI/skills 安装是分开的；需要本地向量记忆时优先使用 WSL。

## 安装内容与 profiles

| 集成 | 主要安装位置 |
| --- | --- |
| Codex | `.codex/config.toml`、`.codex/hooks.json`、6 个 `.codex/agents/*.toml`、6 个 `.agents/skills/compound-*/SKILL.md` |
| Claude Code | `.claude/settings.json`、`.claude/agents/compound/`、`.claude/commands/compound/`、`.claude/skills/compound/` |
| Matt Pocock skills | Codex/Goose/Antigravity：`.agents/skills/<name>/`；Claude：`.claude/skills/<name>/` |
| 持久记忆 | `.compound-agent/lessons/`；可重建缓存位于 `.compound-agent/.cache/` |

上游 38 个 skills 覆盖 engineering、productivity、misc 和 in-progress，**包含实验条目**。每个 skill 随附原始脚本、参考文档、agent metadata、MIT `LICENSE` 和 `SOURCE.md`。它们按固定快照分发，不会在 setup 时联网更新，也不会在安装时自动执行配套脚本。

| Profile | 内容 |
| --- | --- |
| `minimal` | 记忆接入的最小集成，不安装工作流或这 38 个 skills |
| `workflow` | 工作流、角色和全部 38 个 skills；适合新项目的一次安装 |
| `full`（默认） | 包含 `workflow` 内容；Claude 集成还安装研究文档 |

setup 遇到与 bundled 文件内容不同的同名文件会在写入前报错。重复运行相同安装是幂等的。降级至 `minimal` 需要 `--confirm-prune`；bundled 文件的卸载和降级只移除未修改的文件，保留用户改动。持久 lesson JSONL 不会被卸载删除。

## 在 agent 中使用

Codex 原生工作流：

```text
$compound-spec-dev
$compound-plan
$compound-work
$compound-review
$compound-learn
$compound-cook-it
```

Claude Code 使用对应的 `/compound:spec-dev`、`/compound:plan`、`/compound:work`、`/compound:review`、`/compound:compound`、`/compound:cook-it`。

Matt Pocock skills 保留上游名称，例如 Codex 中的 `$grill-me`、`$tdd`、`$code-review`、`$improve-codebase-architecture`。可按需运行 `setup-matt-pocock-skills` 配置项目约定；项目自身的 `AGENTS.md`、issue tracker 和授权规则仍然优先。

安装不会改变当前会话已加载的 skills 清单。安装完成后，在目标项目启动新会话，让 agent 重新发现文件。

## 本地记忆与 embedding

CLI 用 Go 实现，JSONL 是持久记忆的源数据，SQLite/FTS5 提供索引；本地向量能力由 Rust ONNX daemon 提供。安装 skills 与启用向量记忆是两件独立的事。

Linux/macOS/WSL 下，需要语义记忆时可另行构建 daemon（需 Rust/Cargo 及其构建依赖），将它放在 CLI 旁边，再为目标项目下载模型：

```bash
(cd "$CA_FORK_ROOT/rust/embed-daemon" && cargo build --release)
cp "$CA_FORK_ROOT/rust/embed-daemon/target/release/ca-embed" "$CA_FORK_ROOT/go/dist/ca-embed"

# 进入目标项目，模型进入该项目的缓存。
cd "$CA_TARGET_REPO"
"$CA_FORK_ROOT/go/dist/ca" download-model
```

daemon 或模型缺失时，语义功能可能报错。不要把 CLI/skills 安装成功误认为 embedding 已就绪。模型下载需要网络；38 个 bundled skills 已嵌入 CLI，不需要额外下载。

常用命令请始终使用确认过的二进制路径：

```bash
"$CA_FORK_ROOT/go/dist/ca" --help
"$CA_FORK_ROOT/go/dist/ca" setup --help
"$CA_FORK_ROOT/go/dist/ca" list
"$CA_FORK_ROOT/go/dist/ca" stats
"$CA_FORK_ROOT/go/dist/ca" search "your query"
```

记忆操作默认针对当前项目，运行前进入目标项目。捕获 lesson 使用 `ca learn`，不要直接修改 `.compound-agent/lessons/index.jsonl`。

## 更新与开发

更新工具 checkout 后重新构建，再用同一个绝对路径为目标项目运行 setup：

```bash
cd "$CA_FORK_ROOT"
git pull --ff-only origin feature/native-codex
CA_FORK_REVISION="$(git rev-parse --short HEAD)"
mkdir -p go/dist
(cd go && go build \
  -ldflags "-X github.com/nathandelacretaz/compound-agent/internal/build.Version=fork-$CA_FORK_REVISION -X github.com/nathandelacretaz/compound-agent/internal/build.Commit=$CA_FORK_REVISION" \
  -o dist/ca ./cmd/ca)
"$CA_FORK_ROOT/go/dist/ca" setup --repo-root "$CA_TARGET_REPO" --harness claude,codex --profile workflow
```

如果将来模板变更与已安装文件冲突，先阅读报错并保留自己的修改，再手动合并；不要直接删除整个 skills 或记忆目录。

开发验证：

```bash
cd go
go test ./...
go vet ./...
golangci-lint run ./...
```

本仓库使用 `bd`（beads）跟踪任务。项目约束以 [AGENTS.md](AGENTS.md) 为准。

## 文档与来源

- [给 agent 的简明入口](llms.txt)
- [项目指令](AGENTS.md)
- [文档索引](docs/INDEX.md)
- [架构说明](docs/ARCHITECTURE-V2.md)
- [变更记录](CHANGELOG.md)
- [第三方许可证](THIRD-PARTY-LICENSES.md)

本 fork 基于 [Nathan Delacrétaz 的 Compound Agent](https://github.com/Nathandela/compound-agent)，并保留上游署名。Bundled skills 来自 [Matt Pocock](https://github.com/mattpocock/skills)。两者均按 MIT 许可证分发；详见 [LICENSE](LICENSE) 和各 skill 的 `LICENSE`。上游链接用于来源说明，本 fork 的安装入口以本文开头的 Veture1 仓库与功能分支为准。
