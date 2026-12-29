# 数据与路径

## 路径模型

程序涉及这些路径，全部由程序自动探测，用户在设置页可以手动修正：

| 名称 | 内容 | 数量 |
| --- | --- | --- |
| 游戏目录 | `RimWorld/`，包含 `Data/`、`Mods/` 和 `Version.txt` | 可能多个，来自不同 Steam 库或独立安装 |
| 本地模组目录 | `<游戏目录>/Mods` | 每个游戏目录一个 |
| 工坊目录 | `<Steam 库>/steamapps/workshop/content/294100` | 每个 Steam 库一个 |
| 用户数据目录 | 包含 `Config/ModsConfig.xml`、`Saves/`、`Logs/` | 一个 |
| 应用数据目录 | 本程序的配置、方案和备份 | 一个，`os.UserConfigDir()/rimgo/` |

## 自动探测

探测依据稳定信号，不做整盘搜索。候选路径必须通过结构校验才算命中；命中多个时按优先级选默认值，其余列在设置页供切换。非 Steam 安装只做有界浅层探测：最多 2 层目录、每目录最多 500 项，跳过符号链接和隐藏目录，候选必须通过内容校验。

探测来源包括：

- **Steam 库**：按平台常见位置、环境变量和注册表定位 Steam 根目录，再读 `<Steam 根>/steamapps/libraryfolders.vdf` 的所有库项（兼容旧版只列数字键的结构）；无效或不可读的库跳过并记录原因。
- **游戏目录**：每个 Steam 库检查 `<库>/steamapps/common/RimWorld`，要求有 `Data/`，有 `Version.txt` 时读取版本。独立安装支持 Heroic 的 GOG 记录、GOG Galaxy 注册表、标准目录浅层搜索和默认路径兜底；候选要有可解析的 `Version.txt` 或已知可执行文件，macOS 的 `.app` 还要求存在 `Contents/`。
- **本地模组目录**：每个游戏目录下的 `<游戏目录>/Mods`，不存在时按空列表处理，不自动创建。
- **工坊目录**：每个 Steam 库下的 `<库>/steamapps/workshop/content/294100`，存在才加入；模组是其中的数字子目录，目录名即工坊 ID。不扫描下载缓存目录。设置页支持按行填写多个目录，候选追加并去重，保存后立即重扫；未修改探测结果时保留自动模式，手动设置（包括空列表）在重新探测和重启后保留，空列表表示不扫描工坊目录。
- **用户数据目录**：按平台候选检查 `Config/ModsConfig.xml`，取第一个命中的；都不命中时取第一个存在的候选并提示找不到配置。候选包括平台标准 Unity 目录、macOS 1.7 与旧版路径、Flatpak 目录，以及 Linux 下各 Steam 库的 Proton 前缀。

程序只针对 RimWorld 1.7；检测到其他版本时在设置页和诊断中提示不受支持，不承诺行为一致。

## 手动覆盖与回退

“重新探测”会重新执行整套探测流程，手动修改过的路径优先于探测结果。手动标记按字段（游戏目录、本地模组目录、用户数据目录、工坊目录）独立记录，只覆盖被修改的字段；设置页可逐项“回退自动探测”，恢复最近一次探测的默认值并清除手动标记，未修改字段继续跟随探测更新。

设置页显示每个路径的命中来源（如来自哪个 `libraryfolders.vdf` 的哪一项）和校验结果；探测失败时列出候选和原因，供用户手动填写。未在 Steam 库文件中登记的安装位置只能手动指定。

## 模组目录结构

扫描只关心元数据，不索引 `Defs/` 和贴图：

- 模组根目录下必须有 `About/About.xml`（游戏本体是 `Data/<模块>/About/About.xml`）。只有 `About/About.xml.disabled` 时仍算已安装模组，标记为“物理禁用”：照常解析元数据，但不能通过普通“启用”加入启用草稿。RimGo 支持对本地、工坊和官方 `LUDEON` 模块执行物理禁用/解除，即重命名 `About.xml` 与 `About.xml.disabled`，操作可逆；两个文件同时存在时报告冲突，不自动删除或覆盖；解除物理禁用不会自动加入启用列表。
- 官方模块缺失 `About.xml` 时，从 `<游戏目录>/Data/Core/Defs/Misc/ExpansionDefs/ExpansionDefs.xml` 兜底读取 packageId、名称和描述。
- `About/Preview.png` 作为缩略图；`LoadFolders.xml` 只读 1.7 相关条目，用于判断模组是否包含当前版本内容，不展开文件级覆盖计算。
- 工坊模组的目录名记录为 `workshopId`。不处理只有 `.rsc` 文件、没有 `About/About.xml` 的场景模组。

## 元数据解析

只解析 1.7 生效的字段，未知字段忽略：`packageId`、`name`、`author`、`description`、`supportedVersions`、`modDependencies`、`loadAfter`/`loadBefore`、`forceLoadAfter`/`forceLoadBefore`、`incompatibleWith`，以及对应的 `*ByVersion` 版本块。

- `packageId` 统一转小写比较；缺失或为空时按 RimWorld 旧式 ID 算法生成并标记为旧式 ID，缺少 `author` 或 `name` 无法生成时记为无法解析。
- `supportedVersions` 存在但不含 `1.7` 视为版本不支持，普通模组缺失视为版本未知；官方 `LUDEON` 模块缺失时用探测到的游戏版本主次号（如 `1.7`）补全。
- `modDependencies` 支持 `alternativePackageIds`，任意一个满足即算满足。
- 版本块匹配 `<v1.7>`，也接受 `1.7` 或以 `v1.7` 开头的键。命中时整体替换对应的基础块，不再合并，空块等同清空；`forceLoadAfter`/`forceLoadBefore` 不受版本块影响，始终与基础块叠加；其他版本块忽略。

`About.xml` 可能带 BOM、XML 声明或缩进不统一，使用 `encoding/xml` 容错解析。单个文件结构错误时标记该模组为“无法解析”并显示原因，不影响其他模组。

## ModsConfig.xml

1.7 的文件包含 `<version>`、`<activeMods>`、`<knownExpansions>` 等节点，约束如下：

- `version`、`knownExpansions` 和其他未知节点必须原样保留。早期外部管理器写回时曾丢掉这两个节点，导致游戏启动后把拥有的 DLC 全部追加到列表末尾。
- `activeMods` 保留每个 ID 的原始大小写，比较时忽略大小写；写入时只替换该节点的内容。写出的 XML 使用 4 空格缩进、UTF-8 无 BOM 和标准 XML 声明，保持可读即可。
- 启用列表里找不到模组目录的 ID 原样保留，不自动删除，只在诊断中报告缺失。多个模组使用同一 packageId 时也仍报告重复。物理禁用不会改写 `ModsConfig.xml`；界面确认后会从当前启用草稿移除对应项，写入游戏仍由用户保存草稿触发。
- 解析和写回按 ID 是否带 `_steam` 后缀选择副本：裸 ID 的来源优先级为 LUDEON → LOCAL → STEAM_WORKSHOP；带 `_steam` 后缀时工坊副本优先；同来源多副本按路径稳定排序取第一个。`_steam` 后缀写回时原样保留，比较启用状态时忽略它。
- `ModsConfig.xml` 不存在时可在用户明确确认后新建：`version` 取 `Version.txt`，`knownExpansions` 取探测到的官方 DLC，`activeMods` 取当前列表。
- 游戏退出时会用内存中的列表覆盖文件，写入前必须检测游戏是否运行，见 [safe-writes.md](safe-writes.md)。

## 应用数据目录

```
config.json          路径设置、上次使用的端口、界面语言、上次打开的方案
profiles/<id>.json   保存的配置方案（启用列表和元数据）
rules/user.json      用户规则，按 packageId 小写索引
backups/             带时间和原因的 ModsConfig.xml 原样副本，保留最近 N 份
cache/               扫描结果和手动下载的社区规则缓存
```

`config.json` 和方案文件后续升级只加字段，不删字段；缓存可以随时重建，不作为事实来源。
