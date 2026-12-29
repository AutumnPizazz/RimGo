# 发布验收与实机清单

自动验收已完成。这里保留发布前必须在实机执行的事项、验收边界和统一检查方式；Windows/macOS 结论需在对应平台实际执行后填写，不能只用交叉编译结果勾选。

## 验收边界

- 自动测试与浏览器验收使用临时目录，不写入玩家实际的 `ModsConfig.xml`。
- 交叉编译只能证明目标平台可构建；Windows 文件锁、注册表、浏览器启动和 macOS 权限、进程检测需实机确认。
- Windows 文件替换失败且回滚失败时保留的旧文件是恢复依据，不作为普通临时文件删除。
- 普通 `go test ./...` 不依赖真实模组目录、Node 或浏览器；少量只读检查开发机真实目录与 `ModsConfig.xml` 的测试在环境不存在时自动跳过。浏览器验收使用隔离夹具，页面只允许访问测试服务。

## 可选浏览器验收

浏览器验收需要 Node.js、Playwright 和 Chromium；Playwright 只作为开发验收工具，不参与应用构建或运行。

```bash
RIMGO_BROWSER_TEST=1 go test -count=1 -timeout=180s -run 'TestBrowser(Smoke|Workspace)$' -v ./internal/server
```

`scripts/check-browser.mjs` 和 `scripts/check-workspace.mjs` 默认通过 Node 模块解析寻找 `playwright`；已有独立安装时，可通过 `RIMGO_PLAYWRIGHT_MODULE` 指向包目录，通过 `RIMGO_BROWSER_EXECUTABLE` 指定 Chromium 可执行文件。Go 测试创建临时游戏与应用数据目录，启动真实 HTTP 服务并注入确定的进程检测结果，结束时自动清理夹具。

`TestBrowserSmoke` 验证核心操作与安全写入，`TestBrowserWorkspace` 使用 600 项长名称模组及缺失、重复、损坏条目验证布局和大列表交互，覆盖多选与批量启停/移动/整组拖拽、物理禁用筛选与批量解除及草稿移除（含官方模块）、桌面到窄窗的六种尺寸并检查无横向溢出、列表可操作高度、密度、分栏、键盘、窄窗详情及低频页面。可设置 `RIMGO_BROWSER_ARTIFACT_DIR` 保存截图；大列表测试不写 ModsConfig.xml 或新增备份。

## 统一检查与分发

```bash
./scripts/check-linux.sh
./scripts/check-release.sh v0.1.0
```

- `check-linux.sh`：检查 Shell 语法（有 ShellCheck 时附加静态检查）和可用 Node 下的 JavaScript 语法、Go 格式、`vet`、全量测试、竞态检测，以及 `scripts/targets.sh` 定义的 Linux amd64/arm64、Windows amd64、macOS amd64/arm64 五个纯 Go 构建目标。竞态检测需要开发机可用的 C 编译器，不是应用运行依赖。
- `build.sh`：输出五个二进制、原样 `LICENSE`、`README.md`、`docs/*.md` 及 `SHA256SUMS`。可用 `RIMGO_DIST_DIR` 指向独立输出目录；不会清空旧目录，校验和只包含本次构建的文件。
- `check-release.sh`：重新构建并验证校验和、文档逐字一致、清单条目数、目标平台/架构、无 cgo，以及本机目标实际输出的版本号；不启动服务或访问真实游戏配置。其他平台的版本输出仍需实机确认。

这两个检查入口可供 CI 调用；仓库当前尚未配置远端或 CI 平台，也未创建版本标签或推送发布。

## 发布前实机清单（待执行）

每次正式发布记录版本号/提交、系统版本、架构、安装来源与结果；以下不能只用交叉编译结果勾选。所有写入试验先使用游戏配置的副本和独立应用数据目录，不以玩家唯一配置冒险。

### 通用

- [ ] 对应产物的 `-version` 正确；`SHA256SUMS` 校验通过，许可证包含原版权行和排除条款。
- [ ] 从含空格和中文的路径启动，默认浏览器正常打开；浏览器启动失败仍打印可访问 URL，`-no-browser` 可用。
- [ ] 首次探测、候选切换、手动修正、本地与多个工坊目录扫描可用；重新探测和重启不覆盖手动设置。
- [ ] 游戏运行时拒绝保存；检测不确定时逐项确认可取消，取消不改写配置、不产生备份。
- [ ] 对副本保存后 `version`、`knownExpansions`、未知节点保留；备份可原样恢复，方案写入备份原因为 `before-restore`。
- [ ] 端口占用时默认随机端口仍可启动；非环回地址被拒绝；网页退出与 `Ctrl+C` 均能停止服务。

### Windows amd64

- [ ] Steam 注册表、多库路径、GOG 路径及用户数据目录实机探测正确。
- [ ] `tasklist` 能识别实际游戏进程；命令失败不会被当作“游戏已退出”。
- [ ] 目标被其他程序以禁止删除/重命名的共享模式占用、目标只读、目录无写权限时准确报错，原文件仍可找回。
- [ ] 正常替换、恢复与临时文件清理可用；若回滚也失败，错误包含旧文件实际位置，旧文件不被清理。

### macOS amd64 / arm64

- [ ] 两种架构分别启动验证；对系统下载隔离/权限提示如实记录，当前未宣称签名或公证。
- [ ] `.app` 游戏目录与两种用户数据路径正确识别，`open` 可启动浏览器。
- [ ] `pgrep` 正确区分游戏运行、未运行和命令失败；目录权限受限时保存失败且配置不丢失。
