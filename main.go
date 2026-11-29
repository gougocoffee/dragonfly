package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/cmd"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/player/chat"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/pelletier/go-toml"
)

// srvRef is the server instance commands are registered against.
var srvRef *server.Server

// wtpCommand teleports a player to another loaded world.
type wtpCommand struct {
	World string `cmd:"world"`
}

// Run executes /wtp.
func (c wtpCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	p, ok := src.(*player.Player)
	if !ok {
		o.Error("该命令只能由玩家执行。")
		return
	}
	w := srvRef.WorldByName(c.World)
	if w == nil {
		o.Errorf("世界 %v 不存在。可用世界: %v", c.World, worldNames())
		return
	}
	if w == p.Tx().World() {
		o.Errorf("你已经在该世界中了。")
		return
	}
	np, err := p.MoveToWorld(w, w.Spawn())
	if err != nil {
		o.Errorf("传送失败: %v", err)
		return
	}
	_ = np
	o.Printf("已传送到世界 %v。", w.Name())
}

// worldsCommand lists all loaded worlds.
type worldsCommand struct{}

// Run executes /worlds.
func (worldsCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	var list []string
	for _, w := range srvRef.Worlds() {
		if w == nil {
			continue
		}
		d := fmt.Sprint(w.Dimension())
		line := fmt.Sprintf("%v(%v)", w.Name(), strings.ToLower(d))
		if p, ok := src.(*player.Player); ok && p.Tx().World() == w {
			line += " ←所在"
		}
		list = append(list, line)
	}
	o.Printf("已加载世界: %v", strings.Join(list, ", "))
}

func worldNames() []string {
	var names []string
	for _, w := range srvRef.Worlds() {
		if w != nil {
			names = append(names, w.Name())
		}
	}
	return names
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)
	chat.Global.Subscribe(chat.StdoutSubscriber{})

	extraWorlds := flag.String("extra-worlds", "worlds/lobby",
		"多世界：附加世界目录列表（逗号分隔），每个目录一个独立世界，不存在时创建")
	noAuth := flag.Bool("no-auth", false,
		"关闭 Xbox Live 登录校验（网易客户端/离线客户端需要）")
	flag.Parse()

	conf, err := readConfig(slog.Default(), !*noAuth)
	if err != nil {
		panic(err)
	}

	srv := conf.New()
	srv.CloseOnProgramEnd()
	srvRef = srv

	// 多世界：注册命令并创建附加世界。
	cmd.Register(cmd.New("wtp", "传送到其他世界", []string{"world"}, wtpCommand{}))
	cmd.Register(cmd.New("worlds", "列出已加载的世界", nil, worldsCommand{}))
	for _, dir := range strings.Split(*extraWorlds, ",") {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if _, err := srv.AddWorld(dir); err != nil {
			slog.Error("加载附加世界失败", "dir", dir, "err", err)
			continue
		}
	}

	srv.Listen()
	for p := range srv.Accept() {
		_ = p
	}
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
