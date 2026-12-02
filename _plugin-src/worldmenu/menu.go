package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/player/form"
	"github.com/df-mc/dragonfly/server/world"
)

// menuForm 是“全部地图”表单，支持两级：第一级是分类，第二级是分类下的地图。
// 按钮是动态加进去的，所以这里不带任何字段，点哪个按钮靠按钮文字里带的标记来认。
type menuForm struct {
	p *plugin
	// group 是当前表单所在的分类，空表示最顶层。
	group string
}

// Submit 在玩家点了按钮后调用，tx 是玩家当前所在世界的事务。
func (f menuForm) Submit(sub form.Submitter, pressed form.Button, tx *world.Tx) {
	pl, ok := sub.(*player.Player)
	if !ok {
		return
	}
	text := pressed.Text
	f.p.log.Debug("菜单点击", "player", pl.Name(), "text", strings.ReplaceAll(text, "\n", " | "))

	// 点了“返回”：回到顶层列表，不算关表单，直接连着弹下一层。
	if strings.Contains(text, "[back]") {
		f.p.st.navigate(pl.UUID())
		f.p.sendMenu(pl)
		return
	}
	// 点了分类：进入该分类的地图列表。
	if g := markerValue(text, "[group="); g != "" {
		if len(f.p.mapsInGroup(g)) == 0 {
			pl.Messagef("§c分类 §f%v §c里没有地图了。", g)
			return
		}
		f.p.st.navigate(pl.UUID())
		f.p.sendGroup(pl, g)
		return
	}

	name := markerValue(text, "[world=")
	if name == "" {
		return
	}
	m := f.p.mapByName(name)
	if m == nil {
		pl.Messagef("§c世界 §f%v §c已经不存在了。", name)
		return
	}
	// 客户端点了按钮不一定自己收表单，紧接着跨世界重生的话 UI 会一直挂在屏幕上，
	// 所以这里主动关一次，传送结束后再补一次（重生/区块加载期间发包容易丢）。
	f.p.st.closed(pl.UUID())
	pl.CloseForm()
	f.p.later(600*time.Millisecond, "关闭表单", pl.CloseForm)

	if err := f.p.teleport(pl, m); err != nil {
		pl.Messagef("§c传送到 §f%v §c失败：%v", m.display, err)
	}
}

// Close 在玩家点右上角 X 关掉表单时调用：记下“刚关掉”，顺手挡住紧跟着的那次右键。
func (f menuForm) Close(sub form.Submitter, _ *world.Tx) {
	pl, ok := sub.(*player.Player)
	if !ok {
		return
	}
	f.p.st.closed(pl.UUID())
}

// later 是带兜底的定时器：插件里任何脱离世界事务的延时回调都可能 panic，
// 一个 panic 会把整个服务器打掉，所以统一在这里 recover 掉。
func (p *plugin) later(d time.Duration, what string, fn func()) {
	time.AfterFunc(d, func() {
		defer func() {
			if r := recover(); r != nil {
				p.log.Error("延时任务 panic", "task", what, "panic", fmt.Sprint(r))
			}
		}()
		fn()
	})
}

// menuClockSlot 在快捷栏里找菜单钟的格子。
func (p *plugin) menuClockSlot(pl *player.Player) int {
	inv := pl.Inventory()
	for i := 0; i < 9; i++ {
		if s, err := inv.Item(i); err == nil && p.isMenuClock(s) {
			return i
		}
	}
	return -1
}

// openMenu 给玩家弹世界列表。已经开着或者刚关掉还没过冷却就不再弹。
func (p *plugin) openMenu(pl *player.Player) {
	if pl == nil || pl.Dead() {
		return
	}
	if !p.st.open(pl.UUID()) {
		return
	}
	p.sendMenu(pl)
}

// sendMenu 发顶层菜单：直接挂在根上的世界 + 各个分类。
func (p *plugin) sendMenu(pl *player.Player) {
	f := form.NewMenu(menuForm{p: p}, p.cfg.MenuTitle)
	if p.cfg.MenuBody != "" {
		f = f.WithBody(p.cfg.MenuBody)
	}
	for _, m := range p.mapsSnapshot() {
		if m.group != "" {
			continue
		}
		f = f.AddButton(form.NewButton(buttonLabel(m), m.icon))
	}
	for _, g := range p.groups() {
		f = f.AddButton(form.NewButton(groupLabel(g, len(p.mapsInGroup(g))), p.groupIcon()))
	}
	pl.SendForm(f)
}

// sendGroup 发某个分类下的地图列表，末尾带一个返回按钮。
func (p *plugin) sendGroup(pl *player.Player, group string) {
	maps := p.mapsInGroup(group)
	f := form.NewMenu(menuForm{p: p, group: group}, "§l§b"+group).
		WithBody(fmt.Sprintf("§r§7共 §f%v §7张地图，点哪张传哪张。", len(maps)))
	for _, m := range maps {
		f = f.AddButton(form.NewButton(buttonLabel(m), m.icon))
	}
	f = f.AddButton(form.NewButton("§c« 返回\n§r§7回到分类列表 [back]", "textures/ui/arrow_left"))
	pl.SendForm(f)
}

// groupIcon 是分类按钮的图标，可以在配置 icons 里用 "group" 键覆盖。
func (p *plugin) groupIcon() string {
	if p.cfg.Icons != nil {
		if i := p.cfg.Icons["group"]; i != "" {
			return i
		}
	}
	return "textures/items/book_writable"
}

// buttonLabel 造按钮文字，末尾用不可见的 world=世界名 标记，方便回传时认人。
func buttonLabel(m *serverMap) string {
	return fmt.Sprintf("§l§b%v\n§r§7%v §8[world=%v]", m.display, m.desc, m.name)
}

// groupLabel 造分类按钮文字，末尾带 group=分类名 标记。
func groupLabel(group string, n int) string {
	return fmt.Sprintf("§l§b%v\n§r§7%v 张地图 §8[group=%v]", group, n, group)
}

// markerValue 从按钮文字里取出 prefix 标记后面的值。
func markerValue(text, prefix string) string {
	i := strings.LastIndex(text, prefix)
	if i < 0 {
		return ""
	}
	rest := text[i+len(prefix):]
	if j := strings.LastIndex(rest, "]"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}
