package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/entity"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/biome"
	"github.com/df-mc/dragonfly/server/world/generator"
	"github.com/df-mc/dragonfly/server/world/mcdb"
	"github.com/go-gl/mathgl/mgl64"
	"log/slog"
)

// buildMaps 收集“全部地图”：主世界 + 可选的下界/末地 + 手动登记的世界 +
// worlds/ 目录下自动扫描到的世界（支持 worlds/分类/地图 两级目录）。
func (p *plugin) buildMaps() error {
	p.mu.Lock()
	p.maps = nil
	p.mu.Unlock()

	p.addMap(p.srv.World(), "", "", "服务器主世界", "")

	if p.cfg.IncludeVanillaDimensions {
		if w := p.srv.Nether(); w != nil {
			p.addMap(w, "§c下界", "", "下界维度", "")
		}
		if w := p.srv.End(); w != nil {
			p.addMap(w, "§5末地", "", "末地维度", "")
		}
	}

	loaded := make(map[string]bool, len(p.maps))
	for _, m := range p.mapsSnapshot() {
		loaded[m.name] = true
	}

	// 手动登记的世界可以指到 worlds/ 外面。
	for _, c := range p.cfg.Worlds {
		dir := strings.TrimSpace(c.Dir)
		if dir == "" {
			continue
		}
		name := filepath.Base(filepath.Clean(dir))
		if loaded[name] {
			continue
		}
		w, err := openWorld(p.log, dir, name, p.isVoidWorld(name))
		if err != nil {
			p.log.Error("加载世界失败", "dir", dir, "err", err)
			continue
		}
		p.addMap(w, c.Name, c.Icon, c.Desc, c.Group)
		loaded[name] = true
	}

	if p.cfg.AutoLoadWorlds {
		p.scanDir(p.cfg.WorldsDir, "", loaded)
	}
	p.log.Info("地图扫描完成", "总地图数", len(p.mapsSnapshot()), "分类数", len(p.groups()))
	return nil
}

// scanDir 扫描世界目录。目录里有 level.dat 就当世界，没有就当分类目录再往下一层。
func (p *plugin) scanDir(dir, group string, loaded map[string]bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			p.log.Error("扫描世界目录失败", "dir", dir, "err", err)
		}
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		name := e.Name()
		if isWorldDir(full) {
			// 不同分类下可能有同名地图，撞名时用“分类-地图名”当世界名，避免被吞掉。
			if loaded[name] && group != "" {
				name = group + "-" + e.Name()
			}
			if loaded[name] {
				continue
			}
			w, err := openWorld(p.log, full, name, p.isVoidWorld(name))
			if err != nil {
				p.log.Error("加载世界失败", "dir", full, "err", err)
				continue
			}
			p.addMap(w, "", "", "", group)
			loaded[name] = true
			continue
		}
		sub := name
		if group != "" {
			sub = group + " / " + name
		}
		p.scanDir(full, sub, loaded)
	}
}

// isWorldDir 判断一个目录是不是一个世界（有 level.dat）。
func isWorldDir(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "level.dat"))
	return err == nil && !st.IsDir()
}

// openWorld 打开（不存在则创建）一个附加世界。用目录名当世界名，避免所有
// 附加世界都叫 level.dat 里的默认名 "World"。
func openWorld(log *slog.Logger, dir, name string, void bool) (*world.World, error) {
	provider, err := mcdb.Config{Log: log}.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("打开世界目录 %v: %w", dir, err)
	}
	provider.Settings().Name = name
	var gen world.Generator = generator.NewFlat(biome.Plains{}, []world.Block{block.Grass{}, block.Dirt{}, block.Dirt{}, block.Bedrock{}})
	if void {
		// 虚空世界：缺区块的地方什么都不生成，不会出现假草地。
		gen = world.NopGenerator{}
	}
	conf := world.Config{
		Log:       log.With("world", name),
		Dim:       world.Overworld,
		Provider:  provider,
		Generator: gen,
		Entities:  entity.DefaultRegistry,
	}
	return conf.New(), nil
}

// isVoidWorld 判断某个世界是否配置成虚空世界。
func (p *plugin) isVoidWorld(name string) bool {
	for _, v := range p.cfg.VoidWorlds {
		if v == name {
			return true
		}
	}
	return false
}

// addMap 把世界登记进菜单。display/icon/desc 为空时按配置或世界名补默认值。
func (p *plugin) addMap(w *world.World, display, icon, desc, group string) {
	if w == nil {
		return
	}
	p.lockWorld(w)
	name := w.Name()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, m := range p.maps {
		if m.name == name {
			return
		}
	}
	if display == "" {
		display = p.cfg.DisplayNames[name]
	}
	if display == "" {
		display = "§b" + name
	}
	if icon == "" {
		icon = p.cfg.Icons[name]
	}
	if icon == "" {
		icon = "textures/items/compass_item"
	}
	if desc == "" {
		desc = "点击传送到这个世界"
	}
	p.maps = append(p.maps, &serverMap{w: w, name: name, display: display, desc: desc, icon: icon, group: group})
}

// lockWorld 开发阶段用的时间/天气锁定：永久白天 + 晴天。
func (p *plugin) lockWorld(w *world.World) {
	if w == nil {
		return
	}
	if p.cfg.LockDay {
		w.StopTime()
		w.SetTime(p.cfg.DayTime)
	}
	if p.cfg.LockWeather {
		w.StopWeatherCycle()
		w.StopRaining()
		w.StopThundering()
	}
}

// groups 返回所有分类名（保持登记顺序）。
func (p *plugin) groups() []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range p.mapsSnapshot() {
		if m.group == "" || seen[m.group] {
			continue
		}
		seen[m.group] = true
		out = append(out, m.group)
	}
	return out
}

// mapsInGroup 返回某个分类下的全部地图。
func (p *plugin) mapsInGroup(group string) []*serverMap {
	var out []*serverMap
	for _, m := range p.mapsSnapshot() {
		if m.group == group {
			out = append(out, m)
		}
	}
	return out
}

func (p *plugin) mapsSnapshot() []*serverMap {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]*serverMap(nil), p.maps...)
}

// mapByName 按世界名查地图，忽略大小写。
func (p *plugin) mapByName(name string) *serverMap {
	for _, m := range p.mapsSnapshot() {
		if strings.EqualFold(m.name, name) {
			return m
		}
	}
	return nil
}

func (p *plugin) mapByWorld(w *world.World) *serverMap {
	for _, m := range p.mapsSnapshot() {
		if m.w == w {
			return m
		}
	}
	return nil
}

// teleport 把玩家送到目标世界。同世界就是普通传送；跨世界走
// 移除实体 → 在目标世界重新添加 的流程，会话的区块流会自己切过去
// （和 Dragonfly 内部换维度用的是同一套 handleWorldSwitch）。
func (p *plugin) teleport(pl *player.Player, m *serverMap) error {
	if pl == nil || m == nil || m.w == nil {
		return errors.New("目标世界不可用")
	}
	tx := pl.Tx()
	if tx == nil {
		return errors.New("玩家不在任何世界中")
	}
	if tx.World() == m.w {
		pos := safeLanding(tx, m.w, m.w.Spawn())
		pl.Teleport(pos.Vec3Middle())
		return nil
	}
	return p.switchWorld(pl, m)
}

// teleportTo 把玩家送到指定世界的指定坐标。跨世界时用 switchWorld，
// 同世界就直接用 Teleport（坐标超出世界高度会被压回范围内）。
func (p *plugin) teleportTo(pl *player.Player, w *world.World, pos mgl64.Vec3) error {
	if pl == nil || w == nil {
		return errors.New("目标世界不可用")
	}
	tx := pl.Tx()
	if tx == nil {
		return errors.New("玩家不在任何世界中")
	}
	r := w.Range()
	if pos[1] < float64(r.Min()) {
		pos[1] = float64(r.Min())
	}
	if pos[1] > float64(r.Max()) {
		pos[1] = float64(r.Max())
	}
	if tx.World() == w {
		pl.Teleport(pos)
		return nil
	}
	m := p.mapByWorld(w)
	name := w.Name()
	if m != nil {
		name = m.name
	}
	return p.switchWorldPos(pl, w, name, pos)
}

// switchWorld 把玩家换到 m 对应的世界，落点是它的出生点。
func (p *plugin) switchWorld(pl *player.Player, m *serverMap) error {
	tx := pl.Tx()
	src := tx.World()
	origin := pl.Position()
	pl.Wake()
	pl.Extinguish()
	pl.ResetFallDistance()

	handle := tx.RemoveEntity(pl)
	if handle == nil {
		return errors.New("无法把玩家从原世界移除")
	}
	task := m.w.Do(func(ttx *world.Tx) {
		pos := safeLanding(ttx, m.w, m.w.Spawn())
		e := ttx.AddEntityAt(handle, pos.Vec3Middle())
		if np, ok := e.(*player.Player); ok {
			np.Teleport(pos.Vec3Middle())
			np.SetVisible()
		}
		p.log.Info("传送落点", "player", pl.Name(), "world", m.name, "出生点", m.w.Spawn(), "落点", pos)
	})
	if err := task.Err(); err != nil {
		restorePlayer(src, handle, origin)
		return fmt.Errorf("传送到 %v 失败: %w", m.name, err)
	}
	task.OnDone(func(err error) {
		if err != nil {
			restorePlayer(src, handle, origin)
		}
	})
	p.log.Info("跨世界传送", "player", pl.Name(), "from", src.Name(), "to", m.name)
	return nil
}

// switchWorldPos 是 switchWorld 的坐标版：落到指定点而不是出生点。
func (p *plugin) switchWorldPos(pl *player.Player, w *world.World, name string, pos mgl64.Vec3) error {
	tx := pl.Tx()
	src := tx.World()
	origin := pl.Position()
	pl.Wake()
	pl.Extinguish()
	pl.ResetFallDistance()

	handle := tx.RemoveEntity(pl)
	if handle == nil {
		return errors.New("无法把玩家从原世界移除")
	}
	task := w.Do(func(ttx *world.Tx) {
		e := ttx.AddEntityAt(handle, pos)
		if np, ok := e.(*player.Player); ok {
			np.Teleport(pos)
			np.SetVisible()
		}
		p.log.Info("传送落点", "player", pl.Name(), "world", name, "落点", cube.Pos{int(pos[0]), int(pos[1]), int(pos[2])})
	})
	if err := task.Err(); err != nil {
		restorePlayer(src, handle, origin)
		return fmt.Errorf("传送到 %v 失败: %w", name, err)
	}
	task.OnDone(func(err error) {
		if err != nil {
			restorePlayer(src, handle, origin)
		}
	})
	p.log.Info("跨世界传送", "player", pl.Name(), "from", src.Name(), "to", name)
	return nil
}

// restorePlayer 在跨世界传送失败时把玩家放回原世界原位置。
func restorePlayer(w *world.World, handle *world.EntityHandle, pos mgl64.Vec3) {
	w.Do(func(tx *world.Tx) {
		tx.AddEntityAt(handle, pos)
	}).OnDone(func(error) {})
}

// safeLanding 找一个能站人的位置，顺序是：
//  1. 出生点本来就是能站的地方（脚下有方块、头上有两格空气）→ 直接用；
//  2. 出生点下方 32 格内找一块实心方块的顶面（预建地图的出生点常常飘在空中）；
//  3. 还不行就从世界顶部往下找第一块实心方块（超平坦/空岛服常见，地面在最低处）；
//  4. 都不行才退回出生点。
func safeLanding(tx *world.Tx, w *world.World, spawn cube.Pos) cube.Pos {
	r := w.Range()
	if spawn.OutOfBounds(r) {
		spawn = cube.Pos{0, 66, 0}
	}
	if canStand(tx, spawn) {
		return spawn
	}
	for y := spawn[1]; y >= spawn[1]-32 && y > r.Min(); y-- {
		pos := cube.Pos{spawn[0], y, spawn[2]}
		if !isAir(tx, pos) && isAir(tx, pos.Side(cube.FaceUp)) && isAir(tx, pos.Side(cube.FaceUp).Side(cube.FaceUp)) {
			return pos.Side(cube.FaceUp)
		}
	}
	for y := r.Max(); y > r.Min(); y-- {
		pos := cube.Pos{spawn[0], y, spawn[2]}
		if !isAir(tx, pos) && isAir(tx, pos.Side(cube.FaceUp)) && isAir(tx, pos.Side(cube.FaceUp).Side(cube.FaceUp)) {
			return pos.Side(cube.FaceUp)
		}
	}
	return spawn
}

// canStand 判断 pos 这一格能不能站人：脚下（pos 下方）是实心方块，pos 与
// pos 上方都是空气。
func canStand(tx *world.Tx, pos cube.Pos) bool {
	if !isAir(tx, pos) || !isAir(tx, pos.Side(cube.FaceUp)) {
		return false
	}
	return !isAir(tx, pos.Side(cube.FaceDown))
}

func isAir(tx *world.Tx, pos cube.Pos) bool {
	_, ok := tx.Block(pos).(block.Air)
	return ok
}
