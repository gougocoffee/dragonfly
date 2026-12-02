package main

import (
	"errors"
	"strconv"
	"strings"

	"github.com/df-mc/dragonfly/server/cmd"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// registerCommands 注册 /menu /wtp /worlds /tp。
func (p *plugin) registerCommands() {
	cmd.Register(cmd.New("menu", "打开世界传送菜单", []string{"菜单"}, menuCommand{}))
	cmd.Register(cmd.New("wtp", "传送到指定世界的出生点", []string{"world"}, wtpCommand{}))
	cmd.Register(cmd.New("worlds", "列出全部世界", []string{"maps"}, worldsCommand{}))
	cmd.Register(cmd.New("tp", "传送：/tp <玩家|世界> 或 /tp <x> <y> <z> 或 /tp <世界> <x> <y> <z>", []string{"teleport"}, tpCommand{}))
}

// worldNames 返回全部世界名，用于报错提示。
func (p *plugin) worldNames() []string {
	var names []string
	for _, m := range p.mapsSnapshot() {
		names = append(names, m.name)
	}
	return names
}

// menuCommand 是 /menu：补一把钟并打开菜单。
type menuCommand struct{}

func (menuCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	pl, ok := src.(*player.Player)
	if !ok {
		o.Error("该命令只能由玩家执行。")
		return
	}
	current.giveMenuClock(pl)
	current.openMenu(pl)
}

// wtpCommand 是 /wtp <世界名>。
type wtpCommand struct {
	World string `cmd:"world"`
}

func (c wtpCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	pl, ok := src.(*player.Player)
	if !ok {
		o.Error("该命令只能由玩家执行。")
		return
	}
	m := current.mapByName(c.World)
	if m == nil {
		o.Errorf("世界 %v 不存在。可用世界: %v", c.World, strings.Join(current.worldNames(), ", "))
		return
	}
	if err := current.teleport(pl, m); err != nil {
		o.Errorf("传送失败: %v", err)
		return
	}
}

// worldsCommand 是 /worlds：列出全部世界，并标出玩家所在。
type worldsCommand struct{}

func (worldsCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	pl, _ := src.(*player.Player)
	var list []string
	for _, m := range current.mapsSnapshot() {
		line := m.name
		if pl != nil && tx != nil && tx.World() == m.w {
			line += " ←所在"
		}
		list = append(list, line)
	}
	if len(list) == 0 {
		o.Error("没有可用世界。")
		return
	}
	o.Printf("全部世界(%v): %v", len(list), strings.Join(list, ", "))
}

// tpCommand 是通用传送命令，参数全是可选的字符串，这样同一个命令能接
// 名字也能接坐标（Dragonfly 的命令框架是按类型逐位解析的，混着写会报错）：
//
//	/tp <玩家名>              传到那名玩家身边
//	/tp <世界名>              传到那个世界的出生点
//	/tp <x> <y> <z>          在当前世界里传到坐标（支持 ~ 相对）
//	/tp <世界名> <x> <y> <z> 跨世界传到坐标
type tpCommand struct {
	A cmd.Optional[string] `cmd:"a"`
	B cmd.Optional[string] `cmd:"b"`
	C cmd.Optional[string] `cmd:"c"`
	D cmd.Optional[string] `cmd:"d"`
}

func (c tpCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	pl, ok := src.(*player.Player)
	if !ok {
		o.Error("该命令只能由玩家执行。")
		return
	}
	args := make([]string, 0, 4)
	for _, v := range []cmd.Optional[string]{c.A, c.B, c.C, c.D} {
		if s, ok := v.Load(); ok {
			args = append(args, s)
		}
	}
	switch len(args) {
	case 0:
		o.Error("用法：/tp <玩家|世界> 或 /tp <x> <y> <z> 或 /tp <世界> <x> <y> <z>")
	case 1:
		c.teleportName(pl, o, args[0])
	case 3:
		pos, err := parsePos(pl, args[0], args[1], args[2])
		if err != nil {
			o.Errorf("坐标无效: %v", err)
			return
		}
		pl.Teleport(pos)
		current.log.Info("命令传送", "player", pl.Name(), "world", tx.World().Name(), "to", pos)
		o.Printf("已传送至 %.1f %.1f %.1f", pos[0], pos[1], pos[2])
	case 4:
		m := current.mapByName(args[0])
		if m == nil {
			o.Errorf("世界 %v 不存在。可用世界: %v", args[0], strings.Join(current.worldNames(), ", "))
			return
		}
		pos, err := parsePos(pl, args[1], args[2], args[3])
		if err != nil {
			o.Errorf("坐标无效: %v", err)
			return
		}
		if err := current.teleportTo(pl, m.w, pos); err != nil {
			o.Errorf("传送失败: %v", err)
			return
		}
		o.Printf("已传送至 %v 的 %.1f %.1f %.1f", m.name, pos[0], pos[1], pos[2])
	default:
		o.Error("用法：/tp <玩家|世界> 或 /tp <x> <y> <z> 或 /tp <世界> <x> <y> <z>")
	}
}

// teleportName 处理单参数形式：先当玩家名，再当世界名。
func (c tpCommand) teleportName(pl *player.Player, o *cmd.Output, name string) {
	if target := current.playerByName(name); target != nil {
		if target == pl {
			o.Error("不能传送给自己。")
			return
		}
		mtx := target.Tx()
		if mtx == nil {
			o.Error("目标玩家不在任何世界中。")
			return
		}
		if err := current.teleportTo(pl, mtx.World(), target.Position()); err != nil {
			o.Errorf("传送失败: %v", err)
			return
		}
		o.Printf("已传送到玩家 %v 身边。", target.Name())
		return
	}
	m := current.mapByName(name)
	if m == nil {
		o.Errorf("找不到玩家或世界 %v。用 /worlds 看全部世界。", name)
		return
	}
	if err := current.teleport(pl, m); err != nil {
		o.Errorf("传送失败: %v", err)
		return
	}
	o.Printf("已传送到世界 %v。", m.name)
}

// parsePos 解析三个坐标字符串，支持 ~ 表示“以当前位置为基准”的相对坐标。
func parsePos(pl *player.Player, xs, ys, zs string) (mgl64.Vec3, error) {
	cur := pl.Position()
	out := mgl64.Vec3{}
	for i, s := range []string{xs, ys, zs} {
		rel := strings.HasPrefix(s, "~")
		num := strings.TrimPrefix(s, "~")
		if rel && num == "" {
			out[i] = cur[i]
			continue
		}
		f, err := strconv.ParseFloat(num, 64)
		if err != nil {
			return mgl64.Vec3{}, errors.New("「" + s + "」不是数字")
		}
		if rel {
			f += cur[i]
		}
		out[i] = f
	}
	return out, nil
}
