# RimGo

RimGo 是一个用 Go 编写的 RimWorld 1.7 模组管理器，提供本地 Web UI，通过系统默认浏览器访问。目标是帮助玩家管理模组启用列表和加载顺序，并安全地写入 RimWorld 的 `ModsConfig.xml`。

当前状态：项目刚刚起步，只完成了文档，还没有代码。接口、规则和约束仍在评审中，见 `docs/`。

许可证：[MITNC-1.0](LICENSE)（MIT + NO CLAUDE）。

## 文档

- [项目概述与范围](docs/01-overview.md)：要解决的问题、用户、第一版做和不做什么
- [架构与运行方式](docs/02-architecture.md)：Go 内核、本地 WebUI、启动流程、本地服务安全
- [数据与路径](docs/03-data-and-paths.md)：三平台路径探测、`About.xml`、`ModsConfig.xml`、`LoadFolders.xml`
- [排序规则](docs/04-sorting.md)：加载顺序约束的来源、排序算法、冲突与环的处理
- [安全写入与备份](docs/05-safe-writes.md)：原子写、备份、游戏运行检测
- [界面设计](docs/06-ui.md)：页面结构和第一版的交互
- [路线图与决策记录](docs/07-roadmap.md)：里程碑、测试数据和已确定的决策
