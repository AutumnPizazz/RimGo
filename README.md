# RimGo

RimGo 是用 Go 编写的 RimWorld 1.7 模组管理器，提供本地 WebUI，通过系统默认浏览器访问。它帮助玩家扫描模组、管理启用列表和加载顺序、诊断依赖与冲突，并安全地写入 RimWorld 的 `ModsConfig.xml`。

当前状态：M1–M3 和 WebUI 工作台改造已完成；M4 的自动检查、浏览器验收和分发验证已通过，Windows/macOS 实机项待确认。详见 [路线图、现状与风险](docs/roadmap.md) 和 [发布验收与实机清单](docs/release-checklist.md)。

许可证：[MITNC-1.0](LICENSE)（MIT + NO CLAUDE）。

## 文档

文档按主题命名，建议从项目概述和架构开始读：

- [项目概述与范围](docs/overview.md)：要解决的问题、用户、第一版范围、当前不在范围的能力和术语
- [架构与运行方式](docs/architecture.md)：分层结构、启动流程、本地服务防护与并发
- [数据与路径](docs/data-and-paths.md)：路径模型与探测策略、模组元数据、`ModsConfig.xml` 和应用数据
- [排序规则](docs/sorting.md)：约束来源、分层、算法、冲突处理、诊断与规则来源
- [安全写入与备份](docs/safe-writes.md)：写入流程、备份、游戏运行检测和原子写入
- [界面设计](docs/ui.md)：页面结构、核心交互、诊断呈现和界面约定
- [路线图、现状与风险](docs/roadmap.md)：里程碑、测试策略、后续候选、未决事项和风险
- [已确定的决策](docs/decisions.md)：许可、规则、路径、排序、写入和界面等既定决策
- [发布验收与实机清单](docs/release-checklist.md)：验收边界、检查命令和发布前实机清单

## 构建与运行

需要 Go 1.27 或更高版本（go.mod 按开发机版本声明为 `go 1.27.5`）。

```bash
go build -o rimgo ./cmd/rimgo
./rimgo                      # 启动本地 WebUI，自动打开默认浏览器
./rimgo -no-browser          # 只启动服务并打印地址
./rimgo -addr 127.0.0.1:8080 # 固定端口
./rimgo -data-dir ./data     # 覆盖应用数据目录
./rimgo -version

# 交叉编译五个目标到 dist/，附带 LICENSE、README、设计文档和 SHA256SUMS
./scripts/build.sh v0.1.0

# 构建并验证校验和、文档、目标平台与版本号
./scripts/check-release.sh v0.1.0
```

默认监听 `127.0.0.1:0`（系统分配空闲端口），服务只监听环回地址。分发目录可通过 `RIMGO_DIST_DIR` 覆盖；下载后选择对应平台的二进制运行，分发或再打包时需保留完整 `LICENSE`。构建脚本不自动删除输出目录里的旧文件，`SHA256SUMS` 只列入本次构建的五个二进制及配套文档，不包含遗留文件。

## 测试

```bash
go test ./...

# Linux 统一检查：格式、vet、全量测试、竞态检测及五个目标的纯 Go 构建
./scripts/check-linux.sh
```

测试覆盖领域层解析与写回、三平台路径探测夹具、模组扫描、排序与破环、安全写入与备份、方案导入导出、本地服务防护与接口。部分测试会读取开发机上的真实游戏目录与 `ModsConfig.xml`，目录不存在时自动跳过。另有显式启用的 Chromium 浏览器验收，使用隔离夹具，不修改玩家配置，运行方式见 [发布验收与实机清单](docs/release-checklist.md)。

## 代码结构

- `cmd/rimgo`：入口，解析参数、启动 HTTP 服务、打开浏览器
- `internal/rimworld`：领域层，XML 树、`About.xml` / `ModsConfig.xml` / `LoadFolders.xml`、旧式 packageId、静态诊断
- `internal/scan`：三平台路径探测、模组发现与扫描缓存
- `internal/sort`：规则合并、分层、拓扑排序、加权破环与顺序诊断
- `internal/store`：应用配置、方案、备份、游戏进程检测与安全写入
- `internal/server`：JSON API、本地服务防护与内嵌 WebUI
- `internal/server/web`：原生前端源码，由 `go:embed` 内嵌
- `scripts/build.sh`：交叉编译三平台产物与校验和
- `scripts/check-linux.sh`：可供本地或 CI 调用的统一检查入口
- `scripts/check-release.sh`：分发目录、目标元数据和本机版本号验收
- `scripts/targets.sh`：五个构建目标的共享定义
- `scripts/check-browser.mjs`、`scripts/check-workspace.mjs`：可选浏览器验收脚本
