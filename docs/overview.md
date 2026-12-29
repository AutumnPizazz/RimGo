# 项目概述与范围

## 要解决的问题

RimWorld 通过 `ModsConfig.xml` 中的启用列表决定模组的加载顺序。顺序不对会出现红字报错、功能缺失，严重时损坏存档。游戏内置界面只支持拖拽；模组数量达到上百个后，启用、停用、排序、备份和切换整套配置都很难操作。

RimGo 把扫描、排序、诊断和安全写入集中到一个本地网页里，帮助玩家管理启用列表和加载顺序。

## 用户与运行环境

面向在 Linux、Windows 或 macOS 上通过 Steam 或独立方式运行 RimWorld 的玩家。程序是单个可执行文件，运行时不依赖 Go、Python 或 Node.js；启动后只在 `127.0.0.1` 提供 WebUI，并用系统默认浏览器打开。

第一版只支持 RimWorld 1.7。Windows 和 macOS 以路径探测和自动检测为主，不承诺与 Linux 行为完全等价；发布前的实机验收项见 [release-checklist.md](release-checklist.md)。

## 第一版范围

- **扫描**：发现游戏本体模块、本地 `Mods/` 和 Steam 工坊目录中的模组，解析 `About.xml` 中 1.7 生效的元数据。
- **列表**：启用、停用、拖拽排序、搜索、按来源筛选，并支持多选与批量操作。
- **诊断**：检查依赖缺失、重复 packageId、版本不支持、不兼容，以及违反强制加载顺序等问题。
- **自动排序**：按本体固定顺序、依赖、`loadAfter`/`loadBefore` 和 `forceLoad*` 生成满足约束的顺序。
- **保存**：写入 `ModsConfig.xml` 前自动备份并支持恢复；写入前检测游戏是否运行。
- **配置方案**：保存、命名、切换、复制、对比和导入导出多套启用列表。
- **路径探测**：自动探测 Steam 库、游戏目录、本地 `Mods/`、工坊目录和用户数据目录；探测失败或路径变化时可在设置页修正。
- **物理禁用**：通过重命名 `About/About.xml` 管理本地、工坊和官方 `LUDEON` 模组，不删除模组文件。

## 当前不在范围

以下能力不属于第一版；等核心稳定后再评估优先级，候选清单见 [roadmap.md](roadmap.md)：

- Steam 工坊搜索、订阅管理、合集解析和 SteamCMD 下载。
- Git 来源安装和更新。
- 贴图优化（DDS/ZSTD）、AI 诊断与别名生成。
- 多环境隔离、启动游戏和快捷方式部署。
- 错误日志聚类分析。
- 外部元数据库（SteamDB、Use This Instead、No Version Warning）和 `.rsc` 场景模组。

## 对 RimCrow 的借鉴

RimCrow 验证了这些功能对玩家有用。项目借鉴其功能划分，并参考 RimCrow、RimSort 的信息组织与交互，但不复用代码、图标或图片，不逐像素照搬界面。扫描、排序、写入三条核心链路优先做好，其余功能按路线图补充。

## 当前状态

M1（只读内核）、M2（WebUI 最小闭环）、M3（排序与方案）和 WebUI 工作台改造已完成；M4 的自动检查、浏览器验收和分发验证已通过，Windows/macOS 实机项尚未执行。完整状态、后续候选和未决事项见 [roadmap.md](roadmap.md)，验证方式与发布前清单见 [release-checklist.md](release-checklist.md)。

## 许可证

采用 MITNC-1.0（MIT + NO CLAUDE License），全文见根目录 `LICENSE`。它不是 OSI 定义的开源许可，不适合与 GPL/AGPL 代码混用；完整决策见 [decisions.md](decisions.md)。

## 术语

| 术语 | 含义 |
| --- | --- |
| 模组 | 一个包含 `About/About.xml` 的目录，可能位于游戏本体 `Data/`、本地 `Mods/` 或工坊目录 |
| packageId | `About.xml` 中的全局唯一标识，大小写不敏感 |
| 启用列表 | `ModsConfig.xml` 中 `activeMods` 的元素，顺序即加载顺序 |
| 规则 | 约束两个模组先后顺序或不能同时启用的关系 |
| 配置方案 | 一份保存下来的启用列表及其元数据，不等于游戏当前生效的 `ModsConfig.xml` |
| 备份 | 写入前对 `ModsConfig.xml` 的原样副本 |
