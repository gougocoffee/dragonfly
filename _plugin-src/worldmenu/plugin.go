// worldmenu 是一个 Dragonfly 插件：给玩家发一个“菜单钟”，右键空中或方块
// 弹出世界列表表单，点按钮直接跨世界传送；同时提供 /menu、/wtp、/worlds。
//
// 它完全不改 server/* 核心：多世界的创建、跨世界传送都在插件里用公开 API 实现。
package main

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/df-mc/dragonfly/host"
	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// version 是插件版本，只用于日志与 /plugins 输出。
const version = "1.1.6"

// menuName 是菜单钟的自定义名字，也是判断“这是不是菜单钟”的依据。
const menuName = "§r§b菜单 §7· 世界传送"

// plugin 是插件实例。命令回调通过 current 拿到它（每个进程只有一个实例）。
type plugin struct {
	log *slog.Logger
	srv *server.Server
	dir string
	cfg config

	mu   sync.RWMutex
	maps []*serverMap
	// online 记录在线玩家，供 /tp <玩家名> 用名字找人。
	online map[uuid.UUID]*player.Player

	// st 记录每个玩家的表单开关状态，防重复弹窗。
	st states
}

// serverMap 是一个可以传送过去的世界。
type serverMap struct {
	w       *world.World
	name    string // 世界名，/wtp 用
	display string // 菜单上显示的名字
	desc    string
	icon    string
	group   string // 分类（两级菜单的第一级）
}

var current *plugin

// New 是宿主查找的导出符号。
func New() host.Plugin { return &plugin{} }

func (p *plugin) Name() string    { return "worldmenu" }
func (p *plugin) Version() string { return version }

// Enable 在服务器 Listen 之前调用：读配置、加载全部世界、注册命令。
func (p *plugin) Enable(ctx *host.Context) error {
	p.log = ctx.Log
	p.srv = ctx.Server
	p.dir = ctx.Dir
	current = p

	p.st = states{m: make(map[uuid.UUID]*menuState)}
	p.online = make(map[uuid.UUID]*player.Player)
	p.cfg = loadConfig(p.log, p.dir)
	if err := p.buildMaps(); err != nil {
		return err
	}
	p.registerCommands()
	p.log.Info("世界菜单已就绪", "世界数", len(p.mapsSnapshot()))
	return nil
}

// Close 在服务器关闭时收尾：关掉插件自己开的世界，让数据落盘。
func (p *plugin) Close() {
	for _, m := range p.mapsSnapshot() {
		if m.w == nil || m.w == p.srv.World() {
			continue
		}
		if err := m.w.Close(); err != nil {
			p.log.Error("关闭世界失败", "world", m.name, "err", err)
		}
	}
}

// OnJoin 给进服的玩家发菜单钟。
func (p *plugin) OnJoin(pl *player.Player) {
	p.mu.Lock()
	p.online[pl.UUID()] = pl
	p.mu.Unlock()
	p.giveMenuClock(pl)
	if p.cfg.ShowCoordinates {
		pl.ShowCoordinates()
	}
}

// OnQuit 在玩家退出时清掉表单状态。
func (p *plugin) OnQuit(pl *player.Player) {
	p.st.forget(pl.UUID())
	p.mu.Lock()
	delete(p.online, pl.UUID())
	p.mu.Unlock()
}

// playerByName 按名字找在线玩家（忽略大小写）。
func (p *plugin) playerByName(name string) *player.Player {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, pl := range p.online {
		if strings.EqualFold(pl.Name(), name) {
			return pl
		}
	}
	return nil
}

// OnChangeWorld 在玩家换了世界后给一句提示。
func (p *plugin) OnChangeWorld(pl *player.Player, before, after *world.World) {
	if after == nil || before == after {
		return
	}
	if m := p.mapByWorld(after); m != nil {
		pl.Messagef("§a已进入 §f%v", m.display)
	}
	if p.cfg.ShowCoordinates {
		pl.ShowCoordinates()
	}
}

// OnBlockPick 拦掉“拾取方块”：创造模式下客户端点方块时常常顺带发一个拾取请求，
// Dragonfly 收到后会把选中槽切到那块方块所在的格子（player.go 的 PickBlock →
// SetHeldSlot），手里的菜单钟就被顶掉了。所以拿着菜单钟时一律取消拾取。
func (p *plugin) OnBlockPick(ctx *player.Context, pos cube.Pos, b world.Block) {
	pl := ctx.Player()
	// 先记一笔“客户端发过拾取请求”，方便判断快捷栏乱切到底是谁干的。
	p.log.Debug("拾取方块请求", "player", pl.Name(), "pos", fmt.Sprintf("%v", pos),
		"手持菜单钟", p.holdingMenuClock(pl))
	if !p.holdingMenuClock(pl) {
		return
	}
	p.log.Info("拦截拾取方块", "player", pl.Name(), "pos", fmt.Sprintf("%v", pos))
	// 只取消请求。绝不再由服务端发 MobEquipment 去“纠正”选中槽：
	// 强发 SetHeldSlot 会让客户端自己预测一次、服务端再改一次，两边来回拉扯。
	ctx.Cancel()
}

// OnHeldSlotChange 记录每次选中槽变化：服务端只有两种情况会收到它——
// 客户端真的切了快捷栏格（客户端发 MobEquipment），或者插件自己调的 SetHeldSlot。
func (p *plugin) OnHeldSlotChange(ctx *player.Context, from, to int) {
	p.log.Debug("选中槽变化", "player", ctx.Player().Name(), "from", from, "to", to)
}

// OnItemUse 处理右键空中。
func (p *plugin) OnItemUse(ctx *player.Context) {
	pl := ctx.Player()
	if !p.holdingMenuClock(pl) {
		return
	}
	ctx.Cancel()
	if p.st.busy(pl.UUID()) {
		// 表单还开着，或者刚关掉的那一下又被当成右键发上来，直接吞掉。
		return
	}
	p.openMenu(pl)
}

// OnItemUseOnBlock 处理右键方块。箱子、按钮这类可交互方块会被放行，
// 只有点普通方块时才弹菜单，免得抢了开箱子的操作。
func (p *plugin) OnItemUseOnBlock(ctx *player.Context, pos cube.Pos, face cube.Face, clickPos mgl64.Vec3) {
	pl := ctx.Player()
	if !p.holdingMenuClock(pl) {
		return
	}
	if _, ok := pl.Tx().Block(pos).(block.Activatable); ok && !pl.Sneaking() {
		return
	}
	ctx.Cancel()
	if p.st.busy(pl.UUID()) {
		return
	}
	p.openMenu(pl)
}

// menuStack 造一个菜单钟。
func (p *plugin) menuStack() item.Stack {
	return item.NewStack(item.Clock{}, 1).
		WithCustomName(menuName).
		WithLore("§r§7右键空中或方块 打开世界列表")
}

// isMenuClock 判断一个物品是不是菜单钟。
func (p *plugin) isMenuClock(s item.Stack) bool {
	if s.Empty() {
		return false
	}
	if _, ok := s.Item().(item.Clock); !ok {
		return false
	}
	return strings.Contains(s.CustomName(), "菜单")
}

// holdingMenuClock 判断玩家主手是不是菜单钟。
func (p *plugin) holdingMenuClock(pl *player.Player) bool {
	mainHand, _ := pl.HeldItems()
	return p.isMenuClock(mainHand)
}

// giveMenuClock 发钟：已经有一把就不再发；默认放快捷栏最后一格，
// 那一格被占用就找空的快捷栏格，实在没地方就放进背包第一个空位。
func (p *plugin) giveMenuClock(pl *player.Player) {
	inv := pl.Inventory()
	if _, ok := inv.FirstFunc(p.isMenuClock); ok {
		return
	}
	slot := p.cfg.MenuItemSlot
	if slot < 0 || slot > 8 {
		slot = 8
	}
	if s, err := inv.Item(slot); err != nil || !s.Empty() {
		slot = -1
		for i := 0; i < 9; i++ {
			if s, err := inv.Item(i); err == nil && s.Empty() {
				slot = i
				break
			}
		}
		if slot == -1 {
			if i, ok := inv.FirstEmpty(); ok {
				slot = i
			}
		}
	}
	if slot == -1 {
		return
	}
	_ = inv.SetItem(slot, p.menuStack())
}
