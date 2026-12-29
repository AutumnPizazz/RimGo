# 架构与运行方式

## 总体结构

程序是一个单二进制 Go 应用，按三层组织，UI 不直接操作文件系统：

```
cmd/rimgo/            入口：解析参数、启动 HTTP 服务、打开浏览器
internal/rimworld/     领域层：模组模型、About.xml / ModsConfig.xml / LoadFolders.xml 解析
internal/sort/         排序：约束收集、拓扑排序、冲突和环诊断
internal/scan/         扫描：三平台路径探测、本地与工坊模组发现
internal/store/        存储：配置方案、备份记录、应用配置与模组 About 文件物理禁用切换
internal/server/       HTTP：JSON API、静态资源、本地服务防护
internal/server/web/    原生前端源码，直接通过 embed 打进二进制
```

领域层只依赖标准库，不依赖 `net/http` 或 UI 概念，后续做 CLI 或原生 GUI 可以复用；扫描、排序和存储也不依赖前端。前端使用原生 HTML/CSS/JS，不引入构建工具链或外部 CDN，产物用 `go:embed` 内嵌。

前端脚本按职责分工：工作台、诊断、模态与页面状态分别由 `internal/server/web/` 下的本地脚本管理。副本的首选路径、名称和缩略图由领域层选择，前端不另设来源优先级。

## 进程与启动

1. 解析命令行参数：`-addr`（默认 `127.0.0.1:0`）、`-no-browser`、`-data-dir`、`-version`。
2. 加载 `os.UserConfigDir()` 下的应用配置，找不到时进入首次设置流程。
3. 在环回地址启动 HTTP 服务。默认由系统每次分配空闲端口，实际端口只记录到应用配置和终端，不在下次启动时复用；只有显式传 `-addr` 才固定端口。
4. 用系统默认方式打开 `http://127.0.0.1:<port>/`；打开失败不退出，终端继续打印 URL。服务常驻，网页里有“退出程序”按钮，终端 `Ctrl+C` 也能退出。

服务只监听环回地址，不监听 `0.0.0.0`。默认使用随机端口，减少端口冲突时的手动处理。

## 本地服务防护

任何能访问本机端口的网页都能向本地服务发请求，因此防护由服务端统一实施，不依赖前端：

- `Host` 头必须是 `127.0.0.1:<port>` 或 `localhost:<port>`，否则返回 403，防止 DNS rebinding。
- 修改类接口（`POST`/`PUT`/`DELETE`）要求 `Content-Type: application/json`，并带同端口的合法 `Origin` 或 `Referer`。
- 服务启动时生成随机 token 写进页面，JS 请求带 `X-Token` 头；没有 token 的写请求拒绝。
- 目录浏览接口只返回配置相关路径和模组目录，并限制在已配置的根目录内。

## 配置和状态

应用文件放在 `os.UserConfigDir()/rimgo/`（Linux `~/.config/rimgo`，Windows `%APPDATA%\rimgo`，macOS `~/Library/Application Support/rimgo`），不写进游戏目录；结构见 [data-and-paths.md](data-and-paths.md)。

游戏侧读写配置指定的 `ModsConfig.xml` 和备份。模组物理禁用/解除只重命名对应模组目录里的 `About.xml` 与 `About.xml.disabled`，不改写 `ModsConfig.xml`；扫描本身只读模组元数据。

## 并发与文件监听

同一时间只允许一个写入操作：`ModsConfig.xml` 写入和模组物理禁用改名共用进程内互斥锁串行化。

扫描结果按目录 mtime 和缓存文件缓存，不做后台文件监听；用户点刷新时重新扫描。物理禁用/解除成功后由服务端立即重新扫描，避免和游戏同时写目录的竞态。监听端口更新与 Host 校验使用同一互斥锁下的端口快照，避免启动阶段读取尚在更新的端口。

## 错误处理

面向用户的错误统一为 `{code, message, detail}`：`message` 用中文描述发生什么，`detail` 给可定位的路径或原因。前端按 `code` 做提示，不解析 `message`。

写文件失败时不改变原文件，临时文件会清理；物理禁用按单个模组返回成功或失败明细，见 [safe-writes.md](safe-writes.md)。
