# AGENTS.md

## 项目

项目名 RimGo，仓库名 `rimgo`，可执行文件 `rimgo`，应用数据目录 `rimgo`。

RimGo：用 Go 编写的 RimWorld 1.7 模组管理器，本地 WebUI，通过系统默认浏览器访问。当前已完成 M1–M3 的核心实现（领域层、扫描、排序、存储、HTTP 服务与内嵌 WebUI），M4 跨平台打磨进行中。设计文档在 `docs/`，先读 `docs/01-overview.md`、`docs/02-architecture.md`；阶段目标与发布验收见 `docs/08-release-checklist.md`。

## 约定

- 领域层（`internal/rimworld`、`internal/sort`）只依赖 Go 标准库，不依赖 HTTP 或 UI 概念；UI、CLI 都复用这一层。
- 所有写 `ModsConfig.xml` 的路径必须经过 `internal/store` 的备份与原子写入流程，见 `docs/05-safe-writes.md`。
- 前端使用原生 HTML/CSS/JS，构建产物用 `go:embed` 内嵌；不依赖外部 CDN。
- 写 `ModsConfig.xml` 时保留 `version`、`knownExpansions` 及其他未知节点，只替换 `activeMods`。
- 只针对 RimWorld 1.7，不做 1.4–1.6 的兼容分支；`About.xml` 的版本化字段只取 `<v1.7>` 块。
- 路径以自动探测为准，手动填写只是探测失败时的修正手段。
- 许可证是 MITNC-1.0（MIT + NO CLAUDE），修改或分发时不要删掉 `LICENSE` 里的排除条款和版权行。
- 社区规则用 RimSort 的 `communityRules.json` 格式，只作为软约束，第一版不内置规则快照。
- 跨平台逻辑要能在 Linux 上用注入平台名和临时目录夹具测试，不依赖 Windows 实机。
- 未决定的事项列在 `docs/07-roadmap.md`，不要在没有用户确认时自行选定。
- Linux 统一验收用 `scripts/check-linux.sh`，分发验收用 `scripts/check-release.sh`；目标矩阵共用 `scripts/targets.sh`。可选 Chromium 验收由 `RIMGO_BROWSER_TEST=1` 启用，不是应用运行依赖。
- WebUI 工作台改造范围、分阶段目标和验收状态见 `docs/09-webui-refresh.md`；每阶段验收后独立提交，不扩大到分组、下载或排序算法改造。
- 前端分栏比例与密度仅在页面会话内保留；副本名称、路径及缩略图复用领域层副本选择，不在前端另设优先级。
