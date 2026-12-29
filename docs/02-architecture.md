# 架构与运行方式

## 总体结构

程序是一个单二进制 Go 应用，内部分成三层，UI 层不直接碰文件系统：

```
cmd/rimgo/            入口：解析参数、启动 HTTP 服务、打开浏览器
internal/rimworld/     领域层：模组模型、About.xml / ModsConfig.xml / LoadFolders.xml 解析
internal/sort/         排序：约束收集、拓扑排序、冲突和环诊断
internal/scan/         扫描：三平台路径探测、本地与工坊模组发现
internal/store/        存储：配置方案、备份记录、应用配置
internal/server/       HTTP：JSON API、静态资源、本地服务防护
internal/server/web/    原生前端源码，直接通过 embed 打进二进制
```

领域层只依赖标准库，不依赖 `net/http` 或任何 UI 概念，后续如果要做 CLI 或原生 GUI，复用这一层即可。前端优先用原生 HTML/CSS/JS，不引入构建工具链；确实需要组件化时再评估，构建产物必须能被 `go:embed` 内嵌。

前端的 `workspace.js` 管理双列表渲染与交互，`diagnostics.js` 管理问题抽屉、完整诊断和定位，`ui.js` 提供模态、焦点和异步动作保护，`app.js` 管理页面状态、详情和其他页面及安全保存交互；均为本地经典脚本，无外部运行依赖。副本展示使用 API 调用领域层产生的首选路径，不在前端重新定义来源优先级。

## 进程与启动

1. 解析命令行参数：`-addr`（默认 `127.0.0.1:0`）、`-no-browser`、`-data-dir`、`-version`。
2. 加载应用配置（`os.UserConfigDir()` 下的独立目录），找不到时进入首次设置流程。
3. 在 `127.0.0.1` 的端口上启动 HTTP 服务。默认用 `-addr 127.0.0.1:0` 由系统每次分配空闲端口，实际端口只记录到应用配置和终端输出，不在下次启动时复用；只有显式传 `-addr` 时才固定端口。
4. 用系统默认方式打开 `http://127.0.0.1:<port>/`：
   - Linux：`xdg-open <url>`
   - macOS：`open <url>`
   - Windows：`rundll32 url.dll,FileProtocolHandler <url>`
5. 打开浏览器失败不退出，终端继续打印 URL，用户手动访问。服务常驻，网页里有“退出程序”按钮；终端 `Ctrl+C` 也能退出。

服务只监听环回地址，不监听 `0.0.0.0`，默认每次由系统分配端口，减少端口被占用时的手动处理。

## 本地服务防护

任何能访问本机端口的网页都能向本地服务发请求，所以服务端统一做这些检查，而不依赖前端：

- `Host` 头必须是 `127.0.0.1:<port>` 或 `localhost:<port>`，否则返回 403，防止 DNS rebinding。
- 所有修改类接口（`POST`/`PUT`/`DELETE`）必须是 `Content-Type: application/json`，并且带合法的 `Origin` 或 `Referer`（同端口）。缺失或不同来源的请求拒绝。预检由前端触发，跨域页面无法伪造。
- 服务启动时生成一个随机 token 写进页面，JS 请求带 `X-Token` 头；没有 token 的写请求拒绝。token 只在本地页面上下文里可见。
- 只监听 `127.0.0.1`，不暴露任何文件上传下载以外的能力；目录浏览接口只返回配置相关路径和模组目录，且限制在已配置的根目录内。

## 配置和状态

应用自己的文件放在 `os.UserConfigDir()/rimgo/`（Linux `~/.config/rimgo`，Windows `%APPDATA%\rimgo`，macOS `~/Library/Application Support/rimgo`），不写进游戏目录，具体结构见 `03-data-and-paths.md`。游戏侧文件只读写配置里指定的那几个：`ModsConfig.xml` 和它的备份，扫描阶段只读模组目录。

## 并发与文件监听

同一时间只允许一个写入操作，写入用进程内互斥锁串行化。扫描结果按目录 mtime 和缓存文件缓存，不做后台文件监听；用户点刷新时重新扫描，避免和游戏同时写目录带来的竞态。

监听端口更新与 Host 校验使用同一互斥锁下的端口快照，避免启动阶段读取尚在更新的端口；不改变环回地址与同端口校验规则。

## 错误处理

面向用户的错误统一为 `{code, message, detail}`，`message` 用中文描述发生什么，`detail` 给可定位的路径或原因。前端按 `code` 做提示，不解析 `message`。所有涉及写文件的操作失败时不改变原文件，半成品用临时文件清理，见 `05-safe-writes.md`。
