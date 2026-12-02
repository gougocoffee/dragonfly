package main

import (
	"sort"
	"strings"

	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/cmd"
	"github.com/df-mc/dragonfly/server/permission"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
)

// registerPermissionCommands registers the visitor/member/operator/custom
// permission management commands. The commands are only shown to, and can
// only be run by, players with the operator commands ability.
func registerPermissionCommands(srv *server.Server) {
	cmd.Register(cmd.New("op", "将一名玩家设为操作员", []string{"setop"}, opCommand{Server: srv}))
	cmd.Register(cmd.New("deop", "撤销一名玩家的操作员权限", nil, deopCommand{Server: srv}))
	cmd.Register(cmd.New("permission", "查看或设置玩家权限角色", []string{"perm", "setperm"},
		permissionListCommand{Server: srv},
		permissionSetCommand{Server: srv},
	))
	cmd.Register(cmd.New("ability", "开关自定义角色的单项能力", []string{"abilities"}, abilityCommand{Server: srv}))
}

func allowOperator(src cmd.Source) bool {
	p, ok := src.(*player.Player)
	return !ok || p.IsOp()
}

type opCommand struct {
	Server *server.Server `cmd:"-"`
	Target string         `cmd:"player"`
}

func (c opCommand) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c opCommand) Run(src cmd.Source, o *cmd.Output, _ *world.Tx) {
	c.set(o, permission.LevelOperator)
}

func (c opCommand) set(o *cmd.Output, level permission.Level) {
	name := strings.TrimSpace(c.Target)
	if name == "" {
		o.Error("用法: /op <玩家名>")
		return
	}
	if err := c.Server.SetPermission(name, permission.NewRole(level)); err != nil {
		o.Errorf("保存权限失败: %v", err)
		return
	}
	o.Printf("已将 %v 设为%v", name, level.Name())
}

type deopCommand struct {
	Server *server.Server `cmd:"-"`
	Target string         `cmd:"player"`
}

func (c deopCommand) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c deopCommand) Run(src cmd.Source, o *cmd.Output, _ *world.Tx) {
	name := strings.TrimSpace(c.Target)
	if name == "" {
		o.Error("用法: /deop <玩家名>")
		return
	}
	if err := c.Server.SetPermission(name, permission.NewRole(permission.LevelMember)); err != nil {
		o.Errorf("保存权限失败: %v", err)
		return
	}
	o.Printf("已将 %v 设为成员", name)
}

type permissionListCommand struct {
	Server *server.Server `cmd:"-"`
}

func (c permissionListCommand) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c permissionListCommand) Run(src cmd.Source, o *cmd.Output, _ *world.Tx) {
	store := c.Server.Permissions()
	roles := store.Snapshot()
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	sort.Strings(names)
	o.Printf("默认角色: %v（权限文件 %v）", store.Default().Level.Name(), store.Path())
	if len(names) == 0 {
		o.Printf("还没有单独设置过玩家角色")
		return
	}
	for _, name := range names {
		role := roles[name]
		line := name + ": " + role.Level.Name()
		if role.Level == permission.LevelCustom {
			line += " [" + strings.Join(role.Abilities().Names(), ",") + "]"
		}
		o.Printf("%v", line)
	}
}

type permissionSetCommand struct {
	Server *server.Server `cmd:"-"`
	Target string         `cmd:"player"`
	Level  string         `cmd:"level"`
}

func (c permissionSetCommand) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c permissionSetCommand) Run(src cmd.Source, o *cmd.Output, _ *world.Tx) {
	name := strings.TrimSpace(c.Target)
	level, ok := permission.ParseLevel(c.Level)
	if name == "" || !ok {
		o.Error("用法: /permission <玩家名> <visitor|member|operator|custom>")
		return
	}
	role := permission.NewRole(level)
	if level == permission.LevelCustom {
		if current := c.Server.Permissions().Role(name); current.Level == permission.LevelCustom {
			role.Custom = current.Custom
		}
	}
	if err := c.Server.SetPermission(name, role); err != nil {
		o.Errorf("保存权限失败: %v", err)
		return
	}
	o.Printf("已将 %v 设为%v", name, level.Name())
}

type abilityCommand struct {
	Server  *server.Server `cmd:"-"`
	Target  string         `cmd:"player"`
	Ability string         `cmd:"ability"`
	State   string         `cmd:"state"`
}

func (c abilityCommand) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c abilityCommand) Run(src cmd.Source, o *cmd.Output, _ *world.Tx) {
	name := strings.TrimSpace(c.Target)
	ability, ok := permission.ParseAbility(c.Ability)
	state, stateOK := parseOnOff(c.State)
	if name == "" || !ok || !stateOK {
		o.Error("用法: /ability <玩家名> <build|mine|doors|containers|attackplayers|attackmobs|op|invisible|teleport> <on|off>")
		return
	}
	role := c.Server.Permissions().Role(name)
	abilities := role.Abilities()
	if state {
		abilities |= ability
	} else {
		abilities &^= ability
	}
	role = permission.Role{Level: permission.LevelCustom, Custom: abilities}
	if err := c.Server.SetPermission(name, role); err != nil {
		o.Errorf("保存权限失败: %v", err)
		return
	}
	stateName := "关闭"
	if state {
		stateName = "开启"
	}
	o.Printf("已为 %v %v能力「%v」，当前角色: 自定义", name, stateName, c.Ability)
}

func parseOnOff(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "true", "yes", "1", "开", "开启", "启用":
		return true, true
	case "off", "false", "no", "0", "关", "关闭", "禁用":
		return false, true
	}
	return false, false
}
