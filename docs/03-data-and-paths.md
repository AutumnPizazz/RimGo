# 数据与路径

## 路径模型

程序涉及下面这些路径。它们全部由程序自动探测，用户在设置页可以手动修正：

| 名称 | 内容 | 数量 |
| --- | --- | --- |
| 游戏目录 | `RimWorld/`，包含 `Data/`、`Mods/` 和 `Version.txt` | 可能多个，来自不同 Steam 库或独立安装 |
| 本地模组目录 | `<游戏目录>/Mods` | 每个游戏目录一个 |
| 工坊目录 | `<Steam 库>/steamapps/workshop/content/294100` | 每个 Steam 库一个 |
| 用户数据目录 | 包含 `Config/ModsConfig.xml`、`Saves/`、`Logs/` | 一个 |
| 应用数据目录 | 本程序自己的配置、方案、备份 | 一个，`os.UserConfigDir()/rimgo/` |

## 自动探测

原则是依据稳定信号探测，不做整盘搜索。每个候选路径都要通过结构校验才算命中；命中多个时按优先级选默认值，其余列在设置页里供切换。“重新探测”按钮会重新执行整套流程，手动修改过的路径优先于探测结果。非 Steam 安装只做有界浅层探测：最多 2 层目录、每个目录最多 500 项，跳过符号链接和隐藏目录，候选必须通过内容校验。

### Steam 库

先定位 Steam 根目录：

- Linux：`~/.local/share/Steam`、`~/.steam/steam`、`~/.steam/root`、`~/.steam/debian-installation`、Snap 与 Flatpak 的 Steam 目录，环境变量 `STEAM_ROOT` 与 `XDG_DATA_HOME`。
- Windows：`%ProgramFiles(x86)%\Steam`、`%ProgramFiles%\Steam`、`%USERPROFILE%\AppData\Local\Steam`，以及注册表 `HKLM`/`HKCU` 的 `SOFTWARE\Valve\Steam\InstallPath`（含 WOW6432Node）与 `HKCU\Software\Valve\Steam` 的 `SteamPath`；默认实现通过 `advapi32` 读取，开发机为 Linux 未实机验证。
- macOS：`~/Library/Application Support/Steam`。

再读 `<Steam 根>/steamapps/libraryfolders.vdf`，解析每个库项的 `path`，得到全部 Steam 库。同时兼容旧版只列出数字键路径的结构。某个库路径不存在或不可读时跳过，并记录原因。

### 游戏目录

对每个 Steam 库检查 `<库>/steamapps/common/RimWorld`，目录内存在 `Data/` 字段校验通过。存在 `Version.txt` 时读取版本号。

独立安装按下面的顺序探测，所有候选都必须包含可解析的 `Version.txt` 或已知的游戏可执行文件，macOS 的 `.app` 还要求存在 `Contents/`：

- Heroic Games Launcher 的 GOG 安装记录：`installed.json` 里的 `install_path`（Linux 在 `~/.config/heroic/gog_store/`，Windows 在 `%USERPROFILE%\AppData\Roaming\heroic\gog_store\`）。
- Windows 的 GOG Galaxy 注册表：`HKLM\SOFTWARE\WOW6432Node\GOG.com\Games` 下各子键的 `path`，按子键枚举读取，默认实现通过 `advapi32` 调用，开发机未实机验证。
- 标准目录的有界浅层搜索：Linux `~/GOG Games`、`~/Games`；macOS `/Applications`、`~/Applications` 下名为 `RimWorld*.app` 的包；Windows `C:\GOG Games`、`%USERPROFILE%\GOG Games`、`%USERPROFILE%\Games`。
- 常见默认路径兜底，如 Windows 的 `C:\Program Files (x86)\RimWorld`。

开发机当前探测到的游戏目录是 `/mnt/SSD-C/SteamLibrary/steamapps/common/RimWorld`，`Version.txt` 为 `1.7.5041 rev1065`。程序只针对 RimWorld 1.7，检测到其他版本时在设置页和诊断中提示不受支持，不承诺行为一致。

### 本地模组目录

每个检测到的游戏目录对应一个 `<游戏目录>/Mods`。目录不存在时按空列表处理，不自动创建它。

### 工坊目录

每个 Steam 库对应一个 `<库>/steamapps/workshop/content/294100`，存在才加入探测结果；订阅为空时目录可能为空。模组是其中的数字子目录，目录名即工坊 ID。不扫描下载缓存目录。

设置页允许按行填写多个工坊目录，点击探测候选会追加并去重，保存后立即重新扫描。未修改探测结果时保留自动探测模式；修改后或清空目录列表再保存时作为手动设置，重新探测和重启均保留。手动空列表表示不扫描任何工坊目录。

### 用户数据目录

按平台列出候选，逐一检查 `Config/ModsConfig.xml` 是否存在，取第一个命中的；都不命中时取第一个存在的候选目录，并在诊断里提示找不到 `ModsConfig.xml`。

- Linux：`~/.config/unity3d/Ludeon Studios/RimWorld by Ludeon Studios/`，其次 `~/.config/unity3d/Ludeon Studios/RimWorld/`、Flatpak 的 `~/.var/app/com.valvesoftware.Steam/config/unity3d/Ludeon Studios/RimWorld by Ludeon Studios/`，以及每个 Steam 库的 Proton 前缀 `<Steam 库>/steamapps/compatdata/294100/pfx/drive_c/users/steamuser/AppData/LocalLow/Ludeon Studios/RimWorld by Ludeon Studios/`。
- Windows：`%USERPROFILE%\AppData\LocalLow\Ludeon Studios\RimWorld by Ludeon Studios\`，其次 `%USERPROFILE%\AppData\LocalLow\Ludeon Studios\RimWorld\`。
- macOS：1.7 的路径出现了 `~/Library/Application Support/Ludeon Studios/RimWorld/`，旧版是 `~/Library/Application Support/RimWorld/`，两个都作为候选，以是否存在 `Config/ModsConfig.xml` 为准。

### 探测结果与失败处理

设置页对每个路径显示命中来源（例如读的是哪个 `libraryfolders.vdf` 的哪一项）和校验结果。探测失败或找不到模组时，把候选路径和失败原因列出来，用户手动填写；自动探测不会去搜索整个磁盘，未在 Steam 库文件中登记的安装位置只能手动指定。

## 模组目录结构

扫描一个模组时只关心元数据，不索引 `Defs/` 和贴图：

- 模组根目录下必须有 `About/About.xml`（游戏本体是 `Data/<模块>/About/About.xml`）。
- 只有 `About/About.xml.disabled` 时仍算作已安装模组，标记为“物理禁用”：照常解析其中的元数据，但视作未启用。第一版不提供改名为 `.disabled` 的物理切换，启用和停用只通过 `ModsConfig.xml` 的 `activeMods` 表达。
- 官方模块缺失 `About.xml` 时，回退读取 `<游戏目录>/Data/Core/Defs/Misc/ExpansionDefs/ExpansionDefs.xml`：按 `linkedMod` 取 packageId，按 `label` 和 `description` 取名称和描述。
- `About/Preview.png` 作为缩略图。
- 根目录可能有 `LoadFolders.xml`，记录哪些子目录在哪个版本加载；第一版只读其中与 1.7 相关的条目，用于判断模组是否包含当前版本内容，不展开文件级覆盖计算。
- 工坊模组的目录名是工坊 ID（数字字符串），记录为 `workshopId`。
- 不做场景模组（根目录只有 `.rsc` 文件、没有 `About/About.xml` 的目录）。

## About.xml 字段

只解析下面这些，其余忽略；未知字段不报错。只处理针对 1.7 生效的字段和版本块。

| 字段 | 用途 |
| --- | --- |
| `packageId` | 唯一标识，统一转小写后比较；缺失或为空时按 RimWorld 旧规则生成旧式 ID |
| `name` | 显示名 |
| `author` | 显示用 |
| `description` | 详情面板显示，过长截断 |
| `supportedVersions` | 列表存在但不含 `1.7` 时报告 `unsupported_version`；列表缺失时报告 `unknown_version` |
| `modDependencies` | 依赖，每项含 `packageId`；1.7 支持 `alternativePackageIds`，满足其中任意一个即算满足 |
| `modDependenciesByVersion` | 命中 `<v1.7>` 时非追加式替换 `modDependencies`，空块等同清空；其他版本块忽略 |
| `loadAfter` / `loadBefore` | 普通顺序约束 |
| `loadAfterByVersion` / `loadBeforeByVersion` | 命中 `<v1.7>` 时非追加式替换对应的基础块，空块等同清空 |
| `forceLoadAfter` / `forceLoadBefore` | 强制顺序约束，排序时必须满足；不受版本块影响，始终与基础块叠加 |
| `incompatibleWith` | 不兼容，启用时给出警告 |
| `incompatibleWithByVersion` | 命中 `<v1.7>` 时非追加式替换 `incompatibleWith`，空块等同清空 |

版本块匹配 `<v1.7>`，同时接受 `1.7` 或以 `v1.7` 开头的键；命中时用该块的内容整体替换基础块，不再与基础块合并。

缺失 `packageId` 时按 RimWorld 的旧式 ID 算法生成：`description` 缺失时按 `No description provided.` 处理，把描述文本按 UTF-16 码元做 31 进制滚动哈希（初值 23，32 位有符号，取绝对值的前 3 位十进制数字；描述文本为空时后缀取 `none`），再把 `author + 后缀` 和 `name` 两段中的非 ASCII、非字母数字字符替换为 `chr(code % 25 + 65)`，最后用 `.` 拼接。缺少 `author` 或 `name` 导致无法生成时，记为无法解析。生成成功的 ID 在界面和诊断中标记为旧式 ID。

解析要求：文件可能带 BOM、有 XML 声明、缩进不统一。用 `encoding/xml` 容错解析，结构错误时标记该模组为“无法解析”并显示原因，不影响其他模组。

## ModsConfig.xml

结构在 1.7 下是：

```xml
<?xml version='1.0' encoding='UTF-8'?>
<ModsConfigData>
  <version>1.7.5000 rev1275</version>
  <activeMods>
    <li>brrainz.harmony</li>
    ...
  </activeMods>
  <knownExpansions>
    <li>ludeon.rimworld.royalty</li>
    ...
  </knownExpansions>
</ModsConfigData>
```

- `version` 与 `knownExpansions` 必须原样保留，不能删。早期版本的外部管理器出现过写回时丢掉这两个节点、导致游戏启动后把拥有的 DLC 全部追加到列表末尾的问题。
- `activeMods` 保留每个 ID 的原始大小写，比较时忽略大小写。写入时只替换该节点内容，其余节点原样写回。
- 写出的 XML 用 4 空格缩进和 `<?xml version="1.0" encoding="UTF-8"?>`，保持可读，但游戏能读即可。UTF-8 无 BOM。
- 启用列表里找不到对应模组目录的 ID 原样保留，不自动删除，只在诊断中报告 `missing_mod`。
- 多个模组使用同一 packageId 时仍报告 `duplicate_package_id`，解析和写回按 ID 是否带 `_steam` 后缀选择副本：裸 ID 的来源优先级为 LUDEON → LOCAL → STEAM_WORKSHOP，带 `_steam` 后缀时工坊副本优先；同来源有多个副本时按路径稳定排序取第一个。`_steam` 后缀写回时原样保留；RimWorld 自身支持该后缀，并在比较启用状态时忽略它。
- `ModsConfig.xml` 不存在时允许新建：`version` 取 `Version.txt` 的内容，`knownExpansions` 取探测到的官方 DLC，`activeMods` 取当前列表；只有用户明确确认后才创建。
- 游戏进程退出时会覆盖 `ModsConfig.xml`，所以写入前检测游戏是否运行，见 `05-safe-writes.md`。

## 应用数据目录

```
<应用数据目录>/
  config.json          路径设置、上次使用的端口、界面语言、上次打开的方案
  profiles/<id>.json   保存的配置方案（启用列表和元数据）
  rules/user.json      用户规则，按 packageId 小写索引
  backups/<时间>-<原因>.xml   ModsConfig.xml 原样副本，保留最近 N 份
  cache/mods.json      扫描结果缓存，带每个目录的 mtime
  cache/communityRules.json  手动下载的社区规则库缓存
```

`config.json` 和方案文件的格式保持稳定，后续升级只加字段，不删字段。缓存可以随时重建，不作为事实来源。
