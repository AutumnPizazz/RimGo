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

原则是依据稳定信号探测，不做整盘搜索。每个候选路径都要通过结构校验才算命中；命中多个时按优先级选默认值，其余列在设置页里供切换。“重新探测”按钮会重新执行整套流程，手动修改过的路径优先于探测结果。

### Steam 库

先定位 Steam 根目录：

- Linux：`~/.local/share/Steam`、`~/.steam/steam`，以及环境变量 `STEAM_ROOT`。
- Windows：`%ProgramFiles(x86)%\Steam`、`%ProgramFiles%\Steam`，以及注册表 `HKCU\Software\Valve\Steam` 的 `SteamPath`（注册表读取未在开发机验证）。
- macOS：`~/Library/Application Support/Steam`。

再读 `<Steam 根>/steamapps/libraryfolders.vdf`，解析每个库项的 `path`，得到全部 Steam 库。同时兼容旧版只列出数字键路径的结构。某个库路径不存在或不可读时跳过，并记录原因。

### 游戏目录

对每个 Steam 库检查 `<库>/steamapps/common/RimWorld`，目录内存在 `Data/` 字段校验通过。存在 `Version.txt` 时读取版本号。独立安装再补查常见默认路径（如 Windows 的 `C:\Program Files (x86)\RimWorld`）。

开发机当前探测到的游戏目录是 `/mnt/SSD-C/SteamLibrary/steamapps/common/RimWorld`，`Version.txt` 为 `1.7.5041 rev1065`。程序只针对 RimWorld 1.7，检测到其他版本时在设置页和诊断中提示不受支持，不承诺行为一致。

### 本地模组目录

每个检测到的游戏目录对应一个 `<游戏目录>/Mods`。目录不存在时按空列表处理，不自动创建它。

### 工坊目录

每个 Steam 库对应一个 `<库>/steamapps/workshop/content/294100`，存在才加入探测结果；订阅为空时目录可能为空。模组是其中的数字子目录，目录名即工坊 ID。不扫描下载缓存目录。

### 用户数据目录

按平台列出候选，逐一检查 `Config/ModsConfig.xml` 是否存在，取第一个命中的；都不命中时取第一个存在的候选目录，并在诊断里提示找不到 `ModsConfig.xml`。

- Linux：`~/.config/unity3d/Ludeon Studios/RimWorld by Ludeon Studios/`，其次 `~/.config/unity3d/Ludeon Studios/RimWorld/`。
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

## About.xml 字段

只解析下面这些，其余忽略；未知字段不报错。只处理针对 1.7 生效的字段和版本块。

| 字段 | 用途 |
| --- | --- |
| `packageId` | 唯一标识，统一转小写后比较 |
| `name` | 显示名 |
| `author` | 显示用 |
| `description` | 详情面板显示，过长截断 |
| `supportedVersions` | 必须包含 `1.7`，缺失或不包含时提示不支持 |
| `modDependencies` | 依赖，每项含 `packageId`；1.7 支持 `alternativePackageIds`，满足其中任意一个即算满足 |
| `modDependenciesByVersion` | 取 `<v1.7>` 块；存在时覆盖 `modDependencies`，其他版本块忽略 |
| `loadAfter` / `loadBefore` | 普通顺序约束 |
| `loadAfterByVersion` / `loadBeforeByVersion` | 只取 `<v1.7>` 块，其他版本块忽略 |
| `forceLoadAfter` / `forceLoadBefore` | 强制顺序约束，排序时必须满足 |
| `incompatibleWith` | 不兼容，启用时给出警告 |
| `incompatibleWithByVersion` | 只取 `<v1.7>` 块，其他版本块忽略 |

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
- 启用列表里找不到对应模组目录的 ID 原样保留，不自动删除，只在诊断中报告 `missing_mod`；多个模组使用同一 packageId 时只报告 `duplicate_package_id`，排序和保存都不自动取舍。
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
