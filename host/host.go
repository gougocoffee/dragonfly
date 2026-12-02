// Package host 是 Dragonfly 的一个极简原生插件宿主。
//
// Dragonfly 本身是“用库来扩展”的服务器，没有插件机制。这里用 Go 自带的
// plugin 包把 plugins/ 目录下的 *.so 动态加载进来，插件因此可以在完全不改动
// server/* 核心代码的前提下拿到服务器实例、监听玩家事件、注册命令。
//
// 用法（见 main.go）：
//
//	host.LoadAll(srv, "plugins")   // 启动前加载
//	for p := range srv.Accept() { host.PlayerJoined(p) }
//	defer host.Close()             // 关闭时通知插件收尾
//
// 插件的写法见 plugin-src/worldmenu：导出 func New() host.Plugin。
package host

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"plugin"
	"sort"
	"strings"
	"sync"

	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/cmd"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// APIVersion 是宿主与插件之间的接口版本。插件的编译目标必须与宿主保持一致，
// 版本不同的插件在加载时会被拒绝，避免出现莫名其妙的崩溃。
const APIVersion = 1

// Plugin 是所有插件必须实现的接口。插件导出符号 New 必须返回本类型。
type Plugin interface {
	// Name 是插件的唯一名字，同时决定它的配置目录 plugins/<name>/。
	Name() string
	// Version 是插件版本，仅用于日志与 /plugins 输出。
	Version() string
	// Enable 在服务器启动、监听端口之前调用。返回错误时插件被视为加载失败。
	Enable(*Context) error
}

// Context 是宿主交给插件的运行环境。
type Context struct {
	// Log 是带插件名字段的日志器。
	Log *slog.Logger
	// Server 是已创建但尚未 Listen 的服务器实例。
	Server *server.Server
	// Dir 是插件专属目录 plugins/<name>/，已自动创建，用来放配置文件。
	Dir string
}

// 下面这些是可选事件接口：插件按需实现其中任意几个，不必全部实现。

// JoinHandler 在玩家成功出生后调用（此时玩家已在世界里，可以发物品、开表单）。
type JoinHandler interface {
	OnJoin(p *player.Player)
}

// QuitHandler 在玩家退出时调用。
type QuitHandler interface {
	OnQuit(p *player.Player)
}

// ItemUseHandler 在玩家对空气使用物品（右键空中）时调用，可以 ctx.Cancel()。
type ItemUseHandler interface {
	OnItemUse(ctx *player.Context)
}

// ItemUseOnBlockHandler 在玩家对某个方块使用物品（右键方块）时调用，可以 ctx.Cancel()。
type ItemUseOnBlockHandler interface {
	OnItemUseOnBlock(ctx *player.Context, pos cube.Pos, face cube.Face, clickPos mgl64.Vec3)
}

// HeldSlotChangeHandler 在玩家切换选中的快捷栏格时调用。
type HeldSlotChangeHandler interface {
	OnHeldSlotChange(ctx *player.Context, from, to int)
}

// BlockPickHandler 在玩家“拾取方块”（选中方块并把它拿进背包/切到它所在的快捷栏格）
// 时调用，可以 ctx.Cancel()。创造模式下客户端很容易在点方块时顺手发这个请求，
// 会把玩家手里拿着的菜单钟顶掉，所以插件一般会在这里拦一下。
type BlockPickHandler interface {
	OnBlockPick(ctx *player.Context, pos cube.Pos, b world.Block)
}

// ChangeWorldHandler 在玩家所在世界发生变化后调用。
type ChangeWorldHandler interface {
	OnChangeWorld(p *player.Player, before, after *world.World)
}

// CloseHandler 在服务器关闭时调用，插件在这里关掉自己开的世界、文件、协程。
type CloseHandler interface {
	Close()
}

var (
	mu      sync.RWMutex
	plugins []Plugin
	dir     string
)

// LoadAll 扫描 dir 目录下所有 *.so 并依次加载。单个插件失败不会影响其它插件，
// 只会记录错误。
func LoadAll(srv *server.Server, pluginDir string) error {
	mu.Lock()
	dir = pluginDir
	mu.Unlock()

	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		return fmt.Errorf("创建插件目录 %v: %w", pluginDir, err)
	}
	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		return fmt.Errorf("读取插件目录 %v: %w", pluginDir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".so") {
			continue
		}
		files = append(files, e.Name())
	}
	sort.Strings(files)
	if len(files) == 0 {
		slog.Info("插件目录为空，跳过加载", "dir", pluginDir)
		registerCommands()
		return nil
	}
	for _, name := range files {
		path := filepath.Join(pluginDir, name)
		if err := loadOne(srv, pluginDir, path); err != nil {
			slog.Error("插件加载失败", "file", name, "err", err)
		}
	}
	registerCommands()
	return nil
}

// loadOne 打开单个 .so，调用它的 New 并执行 Enable。
func loadOne(srv *server.Server, root, path string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("插件 panic: %v", r)
		}
	}()
	p, err := plugin.Open(path)
	if err != nil {
		return fmt.Errorf("打开 .so: %w", err)
	}
	sym, err := p.Lookup("New")
	if err != nil {
		return fmt.Errorf("缺少导出符号 New: %w", err)
	}
	factory, ok := sym.(func() Plugin)
	if !ok {
		return errors.New("导出符号 New 必须是 func() host.Plugin")
	}
	pl := factory()
	if pl == nil {
		return errors.New("New 返回了 nil")
	}
	name := pl.Name()
	pdir := filepath.Join(root, name)
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		return fmt.Errorf("创建插件配置目录: %w", err)
	}
	ctx := &Context{Log: slog.Default().With("plugin", name), Server: srv, Dir: pdir}
	if err := pl.Enable(ctx); err != nil {
		return fmt.Errorf("Enable: %w", err)
	}
	mu.Lock()
	plugins = append(plugins, pl)
	mu.Unlock()
	slog.Info("插件已加载", "name", name, "version", pl.Version(), "file", filepath.Base(path))
	return nil
}

// snapshot 返回当前已加载插件的快照，避免持锁回调。
func snapshot() []Plugin {
	mu.RLock()
	defer mu.RUnlock()
	return append([]Plugin(nil), plugins...)
}

// PlayerJoined 由服务器的 Accept 循环调用：给玩家装上事件分发器，再通知插件。
func PlayerJoined(p *player.Player) {
	p.Handle(dispatchHandler{})
	for _, pl := range snapshot() {
		if h, ok := pl.(JoinHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnJoin(p)
			}()
		}
	}
}

// Close 通知所有插件收尾。由 main 在服务器关闭后调用。
func Close() {
	for _, pl := range snapshot() {
		if c, ok := pl.(CloseHandler); ok {
			func() {
				defer recoverPlugin(pl)
				c.Close()
			}()
		}
	}
}

func recoverPlugin(pl Plugin) {
	if r := recover(); r != nil {
		slog.Error("插件回调 panic", "plugin", pl.Name(), "panic", r)
	}
}

// dispatchHandler 把玩家事件转发给实现了对应可选接口的插件。
// 它内嵌 player.NopHandler，因此只覆写需要转发的方法。
type dispatchHandler struct {
	player.NopHandler
}

func (dispatchHandler) HandleItemUse(ctx *player.Context) {
	for _, pl := range snapshot() {
		if h, ok := pl.(ItemUseHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnItemUse(ctx)
			}()
			if ctx.Cancelled() {
				return
			}
		}
	}
}

func (dispatchHandler) HandleItemUseOnBlock(ctx *player.Context, pos cube.Pos, face cube.Face, clickPos mgl64.Vec3) {
	for _, pl := range snapshot() {
		if h, ok := pl.(ItemUseOnBlockHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnItemUseOnBlock(ctx, pos, face, clickPos)
			}()
			if ctx.Cancelled() {
				return
			}
		}
	}
}

func (dispatchHandler) HandleQuit(p *player.Player) {
	for _, pl := range snapshot() {
		if h, ok := pl.(QuitHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnQuit(p)
			}()
		}
	}
}

func (dispatchHandler) HandleHeldSlotChange(ctx *player.Context, from, to int) {
	for _, pl := range snapshot() {
		if h, ok := pl.(HeldSlotChangeHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnHeldSlotChange(ctx, from, to)
			}()
			if ctx.Cancelled() {
				return
			}
		}
	}
}

func (dispatchHandler) HandleBlockPick(ctx *player.Context, pos cube.Pos, b world.Block) {
	for _, pl := range snapshot() {
		if h, ok := pl.(BlockPickHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnBlockPick(ctx, pos, b)
			}()
			if ctx.Cancelled() {
				return
			}
		}
	}
}

func (dispatchHandler) HandleChangeWorld(p *player.Player, before, after *world.World) {
	for _, pl := range snapshot() {
		if h, ok := pl.(ChangeWorldHandler); ok {
			func() {
				defer recoverPlugin(pl)
				h.OnChangeWorld(p, before, after)
			}()
		}
	}
}

// pluginsCommand 列出已加载的插件，方便确认 .so 到底有没有跑起来。
type pluginsCommand struct{}

func (pluginsCommand) Run(src cmd.Source, o *cmd.Output, tx *world.Tx) {
	ps := snapshot()
	if len(ps) == 0 {
		o.Error("没有加载任何插件")
		return
	}
	lines := make([]string, 0, len(ps))
	for _, pl := range ps {
		lines = append(lines, fmt.Sprintf("%v v%v", pl.Name(), pl.Version()))
	}
	o.Printf("已加载插件(%v): %v", len(ps), strings.Join(lines, ", "))
}

func registerCommands() {
	cmd.Register(cmd.New("plugins", "列出已加载的插件", []string{"pl"}, pluginsCommand{}))
}
