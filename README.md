<!--suppress ALL -->
<img height="310" alt="image" src="https://user-images.githubusercontent.com/16114089/121805566-0cd81280-cc4c-11eb-9b7d-b5f8a6db4f8d.png" align="right">

# Dragonfly

Dragonfly is a heavily asynchronous server software for Minecraft: Bedrock Edition written in Go. It was written with scalability
and simplicity in mind and aims to make the process of setting up a server and modifying it easy. Unlike other
Minecraft server software, Dragonfly is generally used as a library to extend.

[![Discord Banner 2](https://discordapp.com/api/guilds/623638955262345216/widget.png?style=banner2)](https://discord.gg/U4kFWHhTNR)

## Getting started
Running Dragonfly requires at least **Go 1.26**. After starting the server through one of the methods below,
**ctrl+c** may be used to shut down the server. Also check out the [wiki](https://github.com/df-mc/dragonfly/wiki) for
more detailed info.

#### Installation as library
```shell
go mod init github.com/user/module
go get github.com/df-mc/dragonfly
```

![SetupLibrary](https://user-images.githubusercontent.com/16114089/121804512-0f843900-cc47-11eb-9320-d195393b5a1f.gif)

#### Installation of the latest commit
```shell
git clone https://github.com/df-mc/dragonfly
cd dragonfly
go run main.go
```

![SetupClone](https://user-images.githubusercontent.com/16114089/121804495-ff6c5980-cc46-11eb-8e31-df4d94782e5b.gif)

## Developer info
[![Go Reference](https://pkg.go.dev/badge/github.com/df-mc/dragonfly/server.svg)](https://pkg.go.dev/github.com/df-mc/dragonfly/server)

Dragonfly features a well-documented codebase with an easy-to-use API. Documentation may be found
[here](https://pkg.go.dev/github.com/df-mc/dragonfly/server) and in the subpackages found by clicking *Directories*.

Publishing your project on GitHub? Consider adding the **[#df-mc](https://github.com/topic/df-mc)** topic to your
repository and opening a pull request at [df-wiki](https://github.com/df-mc/wiki) adding your project as a Community
Project to improve its visibility.

## Contributing
Contributions are very welcome! Issues, pull requests and feature requests are highly appreciated. Opening a pull
request? Consider joining our [Discord server](https://discord.gg/U4kFWHhTNR) to discuss your changes! Also have a read through the
[CONTRIBUTING.md](https://github.com/df-mc/dragonfly/blob/master/.github/CONTRIBUTING.md) for more info.

## 多世界 + 世界菜单（插件实现，核心零改动）

以前多世界的代码是直接写进 `server/` 的（`server.AddWorld`、`player.MoveToWorld`），
现在全部撤出去了：`server/server.go`、`server/player/player.go` 已还原成上游版本，
**对核心是 0 改动**。多世界的创建、跨世界传送、菜单界面都在插件里用公开 API 完成。

### 玩法

- 进服自动发一个「菜单钟」，放在快捷栏最后一格（那格有东西就找别的空格）
- **右键空中** 或 **右键方块** → 弹出「世界传送」表单，点按钮直接传过去
- 右键箱子、按钮这类可交互方块不会被抢，照常开箱子
- 命令：`/menu` 开菜单并补钟、`/wtp <世界名>` 传到该世界出生点、`/worlds` 列出全部世界、
  `/plugins` 列出已加载插件
- `/tp` 四种写法：
  - `/tp <玩家名>` 传到那名玩家身边（跨世界也行）
  - `/tp <世界名>` 传到那个世界的出生点
  - `/tp <x> <y> <z>` 在当前世界传到坐标，支持 `~` 相对（`/tp ~ ~10 ~`）
  - `/tp <世界名> <x> <y> <z>` 跨世界传到坐标
- 进服和每次换世界后自动打开左上角坐标显示（配置 `showCoordinates`）

### 目录结构

```
host/                     插件宿主（新包，不碰 server/*）
_plugin-src/worldmenu/    世界菜单插件源码
plugins/                  运行时插件目录，放 *.so
build.sh                  一键构建服务器 + 全部插件
```

`_plugin-src` 前面的下划线是故意的：Go 工具默认忽略下划线开头的目录，
所以 `go build ./...`、golangci-lint 不会把插件当成没有 main 函数的 main 包报错。

### 构建与运行

```shell
./build.sh          # 服务器 -> run/dragonfly-mw，插件 -> run/plugins/*.so
cd run && ./start.sh
```

插件是 Go 原生 plugin（`-buildmode=plugin`），必须和服务器二进制用**同一份源码、
同一个 Go 版本、同样的编译参数**构建，否则加载时会报
`plugin was built with a different version of package ...`。所以插件不要单独
`go build`，统一走 `build.sh`（改了 `host/` 或 `server/` 之后要重新跑一遍）。

macOS 上如果 Command Line Tools 的 SDK 比自带的 ld 新，链接会报
`tapi error: malformed file`，`build.sh` 会自动挑一个能被正确解析的旧 SDK 再编译。

### 配置

`plugins/worldmenu/config.json`，首次启动自动生成：

| 字段 | 说明 |
| --- | --- |
| `menuItemSlot` | 菜单钟默认放第几格快捷栏（0-8） |
| `menuTitle` / `menuBody` | 表单标题与说明文字 |
| `worldsDir` | 附加世界目录，默认 `worlds` |
| `autoLoadWorlds` | 自动把 `worlds/` 下每个子文件夹加载成一个世界 |
| `includeVanillaDimensions` | 是否把下界、末地也列进菜单 |
| `worlds` | 手动登记的世界（可指向 `worlds/` 之外，元素为 `{dir,name,desc,icon}`） |
| `displayNames` | 按世界名覆盖菜单上显示的名字 |
| `icons` | 按世界名覆盖按钮图标（资源包路径，如 `textures/items/compass_item`） |

加新地图：把世界文件夹丢进 `run/worlds/`（可以直接放别的服务器导出的基岩版世界），
重启后菜单里就有了，`/wtp` 的世界名就是文件夹名。

### 写自己的插件

插件就是一个 `package main` 的 Go 包，导出 `func New() host.Plugin`：

```go
package main

import (
	"github.com/df-mc/dragonfly/host"
	"github.com/df-mc/dragonfly/server/player"
)

type myPlugin struct{ log *slog.Logger }

func New() host.Plugin { return &myPlugin{} }

func (p *myPlugin) Name() string    { return "myplugin" }  // 同时是配置目录名
func (p *myPlugin) Version() string { return "0.1.0" }

func (p *myPlugin) Enable(ctx *host.Context) error {
	p.log = ctx.Log          // 带插件名的日志器
	_ = ctx.Server           // 服务器实例
	_ = ctx.Dir              // plugins/myplugin/，已建好
	return nil
}

func (p *myPlugin) OnJoin(pl *player.Player) { pl.Message("你好") }
```

可选实现的接口（实现哪个就收哪个事件，不用全写）：`OnJoin`、`OnQuit`、
`OnItemUse`（右键空中）、`OnItemUseOnBlock`（右键方块）、`OnChangeWorld`、`Close`。
把源码放到 `_plugin-src/你的插件/`，跑 `./build.sh` 就会编成 `run/plugins/你的插件.so`。

### 已知限制

- Go 的 plugin 只支持 Linux / FreeBSD / macOS，Windows 不行
- 跨世界传送走的是会话自带的区块流切换，没有原版的 loading 画面（等于 nk 的即时传送），
  实测区块正常推送、物品栏和聊天都不受影响
