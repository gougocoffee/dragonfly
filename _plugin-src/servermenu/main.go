// servermenu 是一个 Dragonfly 插件：给玩家发一个“跨服指南针”，
// 放在快捷栏第一格，右键空中或方块弹出跨服面板，
// 点“起床战争”通过 WaterdogPE 的快速转服进入 10001。
package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/df-mc/dragonfly/host"
	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/player/form"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

const (
	version = "1.0.0"

	compassName = "§r§b游戏选择器 §7[Use]"
	// bedwarsAddr 必须是 WaterdogPE config.yml 里注册过的下游地址，
	// 代理收到 TransferPacket 后会按地址匹配并做快速转服。
	bedwarsAddr = "127.0.0.1:10001"

	menuCooldown = 600 * time.Millisecond

	// statusAPI 是群组服插件提供的子服人数接口。
	statusAPI     = "http://127.0.0.1:16889/api/servers"
	countPollTime = 5 * time.Second
)

type plugin struct {
	log *slog.Logger
	srv *server.Server

	mu sync.Mutex
	st map[uuid.UUID]*menuState

	countMu sync.RWMutex
	counts  map[string]int
	stop    chan struct{}
}

type menuState struct {
	open     bool
	closedAt time.Time
}

func New() host.Plugin { return &plugin{} }

func (p *plugin) Name() string    { return "servermenu" }
func (p *plugin) Version() string { return version }

func (p *plugin) Enable(ctx *host.Context) error {
	p.log = ctx.Log
	p.srv = ctx.Server
	p.st = make(map[uuid.UUID]*menuState)
	p.stop = make(chan struct{})
	go p.pollCounts()
	p.log.Info("跨服菜单已启用", "起床服", bedwarsAddr, "人数API", statusAPI)
	return nil
}

// Close 停止人数轮询。
func (p *plugin) Close() {
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
	}
}

// pollCounts 定时拉取群组服 API，缓存各子服在线人数。
func (p *plugin) pollCounts() {
	ticker := time.NewTicker(countPollTime)
	defer ticker.Stop()
	p.fetchCounts()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
			p.fetchCounts()
		}
	}
}

type statusResponse struct {
	Servers []struct {
		Name    string `json:"name"`
		Players int    `json:"players"`
	} `json:"servers"`
}

func (p *plugin) fetchCounts() {
	client := http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(statusAPI)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var sr statusResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return
	}
	counts := make(map[string]int, len(sr.Servers))
	for _, s := range sr.Servers {
		counts[strings.ToLower(s.Name)] = s.Players
	}
	p.countMu.Lock()
	p.counts = counts
	p.countMu.Unlock()
}

// countFor 返回某个子服的在线人数。
func (p *plugin) countFor(name string) (int, bool) {
	p.countMu.RLock()
	defer p.countMu.RUnlock()
	if p.counts == nil {
		return 0, false
	}
	n, ok := p.counts[strings.ToLower(name)]
	return n, ok
}

// OnJoin 给进服玩家发跨服指南针，固定放在快捷栏第一格。
func (p *plugin) OnJoin(pl *player.Player) {
	p.giveCompass(pl)
}

// OnQuit 清理表单状态。
func (p *plugin) OnQuit(pl *player.Player) {
	p.mu.Lock()
	delete(p.st, pl.UUID())
	p.mu.Unlock()
}

// OnItemUse 处理右键空中。
func (p *plugin) OnItemUse(ctx *player.Context) {
	pl := ctx.Player()
	if !p.holdingCompass(pl) {
		return
	}
	ctx.Cancel()
	if p.busy(pl) {
		return
	}
	p.open(pl)
}

// OnItemUseOnBlock 处理右键方块：可交互方块（箱子、按钮等）不抢。
func (p *plugin) OnItemUseOnBlock(ctx *player.Context, pos cube.Pos, _ cube.Face, _ mgl64.Vec3) {
	pl := ctx.Player()
	if !p.holdingCompass(pl) {
		return
	}
	if _, ok := pl.Tx().Block(pos).(block.Activatable); ok && !pl.Sneaking() {
		return
	}
	ctx.Cancel()
	if p.busy(pl) {
		return
	}
	p.open(pl)
}

// OnBlockPick 防止创造模式拾取方块把指南针顶掉。
func (p *plugin) OnBlockPick(ctx *player.Context, _ cube.Pos, _ world.Block) {
	if p.holdingCompass(ctx.Player()) {
		ctx.Cancel()
	}
}

func (p *plugin) compassStack() item.Stack {
	return item.NewStack(item.Compass{}, 1).
		WithCustomName(compassName).
		WithLore("§r§7右键空中或方块 打开游戏选择器").
		// 锁在快捷栏里：不能移动、丢弃、移除或用于合成，客户端会显示红角标。
		// 原版 NBT 是 byte：0=无、1=锁在槽位、2=锁在背包（见 Nukkit ItemLockMode）。
		WithNBT("minecraft:item_lock", byte(1))
}

func (p *plugin) isCompass(s item.Stack) bool {
	if s.Empty() {
		return false
	}
	if _, ok := s.Item().(item.Compass); !ok {
		return false
	}
	name := s.CustomName()
	return strings.Contains(name, "游戏选择器") || strings.Contains(name, "跨服")
}

func (p *plugin) holdingCompass(pl *player.Player) bool {
	mainHand, _ := pl.HeldItems()
	return p.isCompass(mainHand)
}

func (p *plugin) giveCompass(pl *player.Player) {
	inv := pl.Inventory()
	// 每次进服都重新生成，确保锁定 NBT 一定存在（物品数据存档不会保留这个标签）。
	if s, err := inv.Item(0); err == nil && !s.Empty() && !p.isCompass(s) {
		// 第一格原来有东西就先挪到背包空格，别把人家的物品顶没了。
		if i, ok := inv.FirstEmpty(); ok {
			_ = inv.SetItem(i, s)
		}
	}
	_ = inv.SetItem(0, p.compassStack())
}

func (p *plugin) busy(pl *player.Player) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	st, ok := p.st[pl.UUID()]
	if !ok {
		return false
	}
	return st.open || time.Since(st.closedAt) < menuCooldown
}

func (p *plugin) markOpen(pl *player.Player) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	st, ok := p.st[pl.UUID()]
	if !ok {
		st = &menuState{}
		p.st[pl.UUID()] = st
	}
	if st.open || time.Since(st.closedAt) < menuCooldown {
		return false
	}
	st.open = true
	return true
}

func (p *plugin) markClosed(pl *player.Player) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st, ok := p.st[pl.UUID()]
	if !ok {
		st = &menuState{}
		p.st[pl.UUID()] = st
	}
	st.open = false
	st.closedAt = time.Now()
}

func (p *plugin) open(pl *player.Player) {
	if pl == nil || pl.Dead() || !p.markOpen(pl) {
		return
	}
	f := form.NewMenu(menuForm{p: p}, "§l§b跨服传送").
		WithBody("§r§7选择要去的服务器，点击后自动切换：")
	text := "§l§b起床战争\n§r§7忆江南 · 4队16人 §8[server=bedwars]"
	if n, ok := p.countFor("bedwars"); ok {
		text = fmt.Sprintf("§l§b起床战争 §r§a%d 人在线\n§r§7忆江南 · 4队16人 §8[server=bedwars]", n)
	}
	f = f.AddButton(form.NewButton(text, "textures/items/iron_sword"))
	pl.SendForm(f)
}

type menuForm struct {
	p *plugin
}

func (f menuForm) Submit(sub form.Submitter, pressed form.Button, _ *world.Tx) {
	pl, ok := sub.(*player.Player)
	if !ok {
		return
	}
	f.p.markClosed(pl)
	pl.CloseForm()
	if !strings.Contains(pressed.Text, "[server=bedwars]") {
		return
	}
	pl.Messagef("§a正在传送你到 §f起床战争§a…")
	if err := pl.Transfer(bedwarsAddr); err != nil {
		pl.Messagef("§c传送失败：%v", err)
		f.p.log.Error("传送失败", "player", pl.Name(), "err", fmt.Sprint(err))
		return
	}
	f.p.log.Info("玩家跨服", "player", pl.Name(), "to", bedwarsAddr)
}

func (f menuForm) Close(sub form.Submitter, _ *world.Tx) {
	if pl, ok := sub.(*player.Player); ok {
		f.p.markClosed(pl)
	}
}
