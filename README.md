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

## 多世界（本分支新增）

本分支在 Dragonfly 上增加了多世界支持：主世界之外可以再加载任意多个**独立存储、
同为主世界维度**的附加世界，玩家可以在它们之间传送。

- 启动参数 `-extra-worlds`：附加世界目录列表，逗号分隔，例如
  `./dragonfly -extra-worlds worlds/lobby,worlds/skyblock`。每个目录是一个独立世界
  （自己的 LevelDB 与 level.dat），不存在时自动创建；世界名取目录名。
- 游戏内命令：
  - `/worlds` 列出所有已加载的世界（标注当前所在）
  - `/wtp <世界名>` 传送到指定世界（落在该世界出生点）
- 启动参数 `-no-auth`：关闭 Xbox Live 登录校验，供网易客户端与离线客户端连接。

代码入口：`server.AddWorld`（创建附加世界）、`server.Worlds`/`WorldByName`（查询）、
`player.MoveToWorld`（跨世界传送）。跨世界切换复用 Dragonfly 自身的
`handleWorldSwitch` 流程，区块流、缓存与实体可见性自动处理。
