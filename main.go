package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/df-mc/dragonfly/host"
	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/player/chat"
	"github.com/pelletier/go-toml"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)
	chat.Global.Subscribe(chat.StdoutSubscriber{})

	noAuth := flag.Bool("no-auth", false,
		"关闭 Xbox Live 登录校验（网易客户端/离线客户端需要）")
	pluginDir := flag.String("plugins", "plugins",
		"插件目录，启动时加载其中的 *.so")
	flag.Parse()

	conf, err := readConfig(slog.Default(), !*noAuth)
	if err != nil {
		panic(err)
	}

	srv := conf.New()
	srv.CloseOnProgramEnd()

	// 多世界、菜单、命令全在插件里，核心 server/* 一行没改。
	if err := host.LoadAll(srv, *pluginDir); err != nil {
		slog.Error("加载插件失败", "err", err)
	}
	registerPermissionCommands(srv)

	srv.Listen()
	for p := range srv.Accept() {
		host.PlayerJoined(p)
	}
	host.Close()
}

// readConfig reads the configuration from the config.toml file, or creates the
// file if it does not yet exist.
func readConfig(log *slog.Logger, authEnabled bool) (server.Config, error) {
	c := server.DefaultConfig()
	var zero server.Config
	if _, err := os.Stat("config.toml"); os.IsNotExist(err) {
		data, err := toml.Marshal(c)
		if err != nil {
			return zero, fmt.Errorf("encode default config: %v", err)
		}
		if err := os.WriteFile("config.toml", data, 0644); err != nil {
			return zero, fmt.Errorf("create default config: %v", err)
		}
		return c.Config(log)
	}
	data, err := os.ReadFile("config.toml")
	if err != nil {
		return zero, fmt.Errorf("read config: %v", err)
	}
	if err := toml.Unmarshal(data, &c); err != nil {
		return zero, fmt.Errorf("decode config: %v", err)
	}
	c.Server.AuthEnabled = authEnabled
	return c.Config(log)
}
