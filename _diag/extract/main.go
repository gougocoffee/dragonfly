package main

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/biome"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/df-mc/dragonfly/server/world/mcdb"
	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
)

var reg = world.DefaultBlockRegistry
var rng = world.Overworld.Range()

type key = [2]int32

func main() {
	mode := os.Getenv("MODE")
	if mode == "" {
		mode = "extract"
	}
	if len(os.Args) < 6 {
		fmt.Println("用法: extract <源世界> <新世界> <种子X> <种子Z> <半径> [世界名]")
		return
	}
	src, dst := os.Args[1], os.Args[2]
	sx, _ := strconv.Atoi(os.Args[3])
	sz, _ := strconv.Atoi(os.Args[4])
	rad, _ := strconv.Atoi(os.Args[5])
	worldName := "游戏房间等待大厅"
	if len(os.Args) > 6 {
		worldName = os.Args[6]
	}

	reg.Finalize()
	if mode == "rebiome" {
		rebiome(dst, sx, sz, rad)
		return
	}
	if mode == "clone" {
		dx, _ := strconv.Atoi(os.Getenv("DX"))
		dy, _ := strconv.Atoi(os.Getenv("DY"))
		dz, _ := strconv.Atoi(os.Getenv("DZ"))
		spawnX, _ := strconv.Atoi(os.Getenv("SPAWNX"))
		spawnY, _ := strconv.Atoi(os.Getenv("SPAWNY"))
		spawnZ, _ := strconv.Atoi(os.Getenv("SPAWNZ"))
		cloneWorld(src, dst, sx, sz, rad, dx, dy, dz, cube.Pos{spawnX, spawnY, spawnZ}, worldName)
		return
	}
	chunks := load(src, sx-rad, sx+rad, sz-rad, sz+rad)
	fmt.Printf("读取区块 %d 个（%d..%d × %d..%d）\n", len(chunks),
		(sx-rad)>>4, (sx+rad)>>4, (sz-rad)>>4, (sz+rad)>>4)

	occ := map[key]bool{}
	for p, c := range chunks {
		occ[p] = false
		for x := 0; x < 16 && !occ[p]; x++ {
			for z := 0; z < 16 && !occ[p]; z++ {
				for y := rng.Max(); y >= rng.Min(); y-- {
					if !isAir(c.Block(uint8(x), int16(y), uint8(z), 0)) {
						occ[p] = true
						break
					}
				}
			}
		}
	}
	if mode == "woolbox" {
		minBX, maxBX, minBZ, maxBZ := 1<<30, -1<<30, 1<<30, -1<<30
		minBY, maxBY := 1<<30, -1<<30
		perY := map[int]int{}
		cnt := 0
		has := func(n string, subs ...string) bool {
			for _, sub := range subs {
				for i := 0; i+len(sub) <= len(n); i++ {
					if n[i:i+len(sub)] == sub {
						return true
					}
				}
			}
			return false
		}
		for p, c := range chunks {
			px, pz := int(p[0])*16, int(p[1])*16
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					for y := rng.Min(); y <= rng.Max(); y++ {
						rid := c.Block(uint8(x), int16(y), uint8(z), 0)
						if isAir(rid) {
							continue
						}
						n := name(rid)
						minYF, _ := strconv.Atoi(os.Getenv("MINY"))
						if y < minYF {
							continue
						}
						if !has(n, "_wool", "_concrete", "_terracotta", "_stained_glass", "red_sandstone", "redstone") {
							continue
						}
						gx, gz := px+x, pz+z
						cnt++
						perY[y]++
						if gx < minBX {
							minBX = gx
						}
						if gx > maxBX {
							maxBX = gx
						}
						if gz < minBZ {
							minBZ = gz
						}
						if gz > maxBZ {
							maxBZ = gz
						}
						if y < minBY {
							minBY = y
						}
						if y > maxBY {
							maxBY = y
						}
					}
				}
			}
		}
		fmt.Printf("彩色方块 %d 个：x=%d..%d z=%d..%d y=%d..%d\n", cnt, minBX, maxBX, minBZ, maxBZ, minBY, maxBY)
		var ys []int
		for y := range perY {
			ys = append(ys, y)
		}
		sort.Ints(ys)
		for _, y := range ys {
			fmt.Printf("  y=%4d %d\n", y, perY[y])
		}
		return
	}
	if mode == "hist" {
		cnt := map[string]int{}
		for p, c := range chunks {
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					for y := rng.Min(); y <= rng.Max(); y++ {
						rid := c.Block(uint8(x), int16(y), uint8(z), 0)
						if isAir(rid) {
							continue
						}
						cnt[name(rid)]++
					}
				}
			}
			_ = p
		}
		type kv struct {
			n string
			c int
		}
		var l []kv
		for n, c := range cnt {
			l = append(l, kv{n, c})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].c > l[j].c })
		for i, e := range l {
			if i >= 40 {
				break
			}
			fmt.Printf("  %-42s %d\n", e.n, e.c)
		}
		return
	}
	if mode == "top" {
		cnt := map[string]int{}
		for p, c := range chunks {
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					for y := rng.Max(); y >= rng.Min(); y-- {
						rid := c.Block(uint8(x), int16(y), uint8(z), 0)
						if isAir(rid) {
							continue
						}
						cnt[name(rid)]++
						break
					}
				}
			}
			_ = p
		}
		type kv struct {
			n string
			c int
		}
		var l []kv
		for n, c := range cnt {
			l = append(l, kv{n, c})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].c > l[j].c })
		for i, e := range l {
			if i >= 20 {
				break
			}
			fmt.Printf("  顶层 %-40s %d\n", e.n, e.c)
		}
		return
	}
	if mode == "unclassified" {
		cnt := map[string]int{}
		for _, c := range chunks {
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					for y := rng.Max(); y >= rng.Min(); y-- {
						rid := c.Block(uint8(x), int16(y), uint8(z), 0)
						if isAir(rid) {
							continue
						}
						col := blockColor(name(rid))
						if col.R == 255 && col.G == 60 && col.B == 255 {
							cnt[name(rid)]++
						}
						break
					}
				}
			}
		}
		for n, c := range cnt {
			fmt.Printf("  未归类顶层 %-40s %d\n", n, c)
		}
		return
	}
	if mode == "render" {
		renderPNG(chunks, os.Getenv("OUT"), sx-rad, sx+rad, sz-rad, sz+rad)
		return
	}
	if mode == "view" || mode == "scan" {
		printView(occ, chunks, sx, sz, rad)
		return
	}

	// 1. 从种子所在列做 XZ 连通泛洪，得到这栋建筑（这一片地形）的列集合
	cols := flood(occ, key{int32(sx) >> 4, int32(sz) >> 4}, sx, sz)
	minX, maxX, minZ, maxZ := 1<<30, -1<<30, 1<<30, -1<<30
	for p := range cols {
		if int(p[0])*16 < minX {
			minX = int(p[0]) * 16
		}
		if int(p[0])*16+15 > maxX {
			maxX = int(p[0])*16 + 15
		}
		if int(p[1])*16 < minZ {
			minZ = int(p[1]) * 16
		}
		if int(p[1])*16+15 > maxZ {
			maxZ = int(p[1])*16 + 15
		}
	}
	minY, maxY := 1<<30, -1<<30
	for p := range cols {
		c := chunks[p]
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := rng.Min(); y <= rng.Max(); y++ {
					if isAir(c.Block(uint8(x), int16(y), uint8(z), 0)) {
						continue
					}
					if y < minY {
						minY = y
					}
					if y > maxY {
						maxY = y
					}
				}
			}
		}
	}
	fmt.Printf("连通块：%d 个区块列，包围盒 x=%d..%d y=%d..%d z=%d..%d（%d×%d×%d）\n",
		len(cols), minX, maxX, minY, maxY, minZ, maxZ, maxX-minX+1, maxY-minY+1, maxZ-minZ+1)

	// 2. 侧视图：xz 投影里每一层有多少方块，用来确认垂直范围没漏
	rows := map[int]int{}
	for p := range cols {
		c := chunks[p]
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := rng.Min(); y <= rng.Max(); y++ {
					if !isAir(c.Block(uint8(x), int16(y), uint8(z), 0)) {
						rows[y]++
					}
				}
			}
		}
	}
	var ys []int
	for y := range rows {
		ys = append(ys, y)
	}
	sort.Ints(ys)
	fmt.Println("各高度方块数：")
	for _, y := range ys {
		fmt.Printf("  y=%4d  %d\n", y, rows[y])
	}

	// 3. 复制到新世界（虚空：mcdb 只写我们搬过去的区块）
	_ = os.MkdirAll(dst, 0o755)
	db, err := mcdb.Open(dst)
	if err != nil {
		panic(err)
	}
	defer db.Close()

	plain := uint32(biome.Plains{}.EncodeBiome())
	moved := 0
	for p := range cols {
		c := chunks[p]
		nc := chunk.New(reg, rng)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := minY; y <= maxY; y++ {
					rid := c.Block(uint8(x), int16(y), uint8(z), 0)
					if isAir(rid) {
						continue
					}
					nc.SetBlock(uint8(x), int16(y), uint8(z), 0, rid)
					moved++
				}
			}
		}
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := rng.Min(); y <= rng.Max(); y++ {
					nc.SetBiome(uint8(x), int16(y), uint8(z), plain)
				}
			}
		}
		if err := db.StoreColumn(world.ChunkPos{p[0], p[1]}, world.Overworld, &chunk.Column{Chunk: nc}); err != nil {
			panic(err)
		}
	}
	fmt.Printf("搬走方块 %d 个，写入区块 %d 个\n", moved, len(cols))

	// 4. 出生点：种子点附近，地面层（最低的可站立点），脚下实心、上方两格空气
	spawn := cube.Pos{sx, minY, sz}
	best := int64(1) << 62
	for y := minY; y <= maxY; y++ {
		for p := range cols {
			c := chunks[p]
			px, pz := int(p[0])*16, int(p[1])*16
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					rid := c.Block(uint8(x), int16(y), uint8(z), 0)
					if isAir(rid) || nonSolid(rid) {
						continue
					}
					if !isAir(c.Block(uint8(x), int16(y+1), uint8(z), 0)) ||
						!isAir(c.Block(uint8(x), int16(y+2), uint8(z), 0)) {
						continue
					}
					dx, dz := int64(px+x-sx), int64(pz+z-sz)
					if d := dx*dx + dz*dz; d < best {
						best = d
						spawn = cube.Pos{px + x, y + 1, pz + z}
					}
				}
			}
		}
	}
	fmt.Printf("出生点 = %v\n", spawn)

	s := db.Settings()
	s.Name = worldName
	s.Spawn = spawn
	s.Time = 6000
	s.TimeCycle = false
	s.WeatherCycle = false
	db.SaveSettings(s)
	fmt.Printf("完成：%s（世界名 %q）\n", dst, worldName)
}

// cloneWorld 把 source 世界里的一片方块整体平移 (dx,dy,dz) 后写进 dst 新世界（虚空）。
func cloneWorld(src, dst string, sx, sz, rad, dx, dy, dz int, spawn cube.Pos, worldName string) {
	chunks := load(src, sx-rad, sx+rad, sz-rad, sz+rad)
	fmt.Printf("源区块 %d 个\n", len(chunks))
	target := map[key]*chunk.Chunk{}
	plain := uint32(biome.Jungle{}.EncodeBiome())
	moved := 0
	minY, maxY := 1<<30, -1<<30
	for p, c := range chunks {
		px, pz := int(p[0])*16, int(p[1])*16
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := rng.Min(); y <= rng.Max(); y++ {
					rid := c.Block(uint8(x), int16(y), uint8(z), 0)
					if isAir(rid) {
						continue
					}
					nx, ny, nz := px+x+dx, y+dy, pz+z+dz
					tp := key{int32(nx) >> 4, int32(nz) >> 4}
					nc, ok := target[tp]
					if !ok {
						nc = chunk.New(reg, rng)
						for bx := 0; bx < 16; bx++ {
							for bz := 0; bz < 16; bz++ {
								for by := rng.Min(); by <= rng.Max(); by++ {
									nc.SetBiome(uint8(bx), int16(by), uint8(bz), plain)
								}
							}
						}
						target[tp] = nc
					}
					nc.SetBlock(uint8(nx&15), int16(ny), uint8(nz&15), 0, rid)
					moved++
					if ny < minY {
						minY = ny
					}
					if ny > maxY {
						maxY = ny
					}
				}
			}
		}
	}
	// 出生点那一格如果是草/花之类的装饰方块，直接清成空气，保证站姿干净
	if os.Getenv("CLEAR") == "1" {
		tp := key{int32(spawn.X()) >> 4, int32(spawn.Z()) >> 4}
		if nc, ok := target[tp]; ok {
			rid := nc.Block(uint8(spawn.X()&15), int16(spawn.Y()), uint8(spawn.Z()&15), 0)
			n := name(rid)
			plant := false
			for _, sub := range []string{"grass", "fern", "flower", "dandelion", "poppy", "bluet", "daisy", "tulip", "sapling"} {
				for i := 0; i+len(sub) <= len(n); i++ {
					if n[i:i+len(sub)] == sub {
						plant = true
					}
				}
			}
			if plant {
				nc.SetBlock(uint8(spawn.X()&15), int16(spawn.Y()), uint8(spawn.Z()&15), 0, reg.AirRuntimeID())
				moved--
				fmt.Printf("清掉出生点上的装饰方块 %s\n", n)
			}
		}
	}
	fmt.Printf("平移后写入 %d 个方块，目标区块 %d 个，y=%d..%d\n", moved, len(target), minY, maxY)

	_ = os.MkdirAll(dst, 0o755)
	db, err := mcdb.Open(dst)
	if err != nil {
		panic(err)
	}
	for p, c := range target {
		if err := db.StoreColumn(world.ChunkPos{p[0], p[1]}, world.Overworld, &chunk.Column{Chunk: c}); err != nil {
			panic(err)
		}
	}
	s := db.Settings()
	s.Name = worldName
	s.Spawn = spawn
	s.Time = 6000
	s.TimeCycle = false
	s.WeatherCycle = false
	db.SaveSettings(s)
	if err := db.Close(); err != nil {
		panic(err)
	}
	fmt.Printf("已写入 %s：世界名 %q 出生点 %v\n", dst, worldName, spawn)
}

func rebiome(dir string, sx, sz, rad int) {
	biomeName := os.Getenv("BIOME")
	var bcode uint32
	switch biomeName {
	case "jungle", "":
		bcode = uint32(biome.Jungle{}.EncodeBiome())
	case "jungle_edge":
		bcode = uint32(biome.JungleEdge{}.EncodeBiome())
	case "jungle_hills":
		bcode = uint32(biome.JungleHills{}.EncodeBiome())
	default:
		panic("未知群系: " + biomeName)
	}
	db, err := mcdb.Open(dir)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	changed, sample := 0, false
	for cxi := (sx - rad) >> 4; cxi <= (sx+rad)>>4; cxi++ {
		for czi := (sz - rad) >> 4; czi <= (sz+rad)>>4; czi++ {
			pos := world.ChunkPos{int32(cxi), int32(czi)}
			col, err := db.LoadColumn(pos, world.Overworld)
			if err != nil {
				continue
			}
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					for y := rng.Min(); y <= rng.Max(); y++ {
						col.Chunk.SetBiome(uint8(x), int16(y), uint8(z), bcode)
					}
				}
			}
			if err := db.StoreColumn(pos, world.Overworld, col); err != nil {
				panic(err)
			}
			changed++
			if !sample {
				sample = true
				fmt.Printf("抽查区块 (%d,%d) 群系 y=-64/0/64/200 = %d/%d/%d/%d\n", cxi, czi,
					col.Chunk.Biome(0, int16(rng.Min()), 0), col.Chunk.Biome(0, 0, 0), col.Chunk.Biome(0, 64, 0), col.Chunk.Biome(0, 200, 0))
			}
		}
	}
	fmt.Printf("群系已改为 %q（编码 %d），共重写 %d 个区块\n", biomeName, bcode, changed)
}

func load(src string, minX, maxX, minZ, maxZ int) map[key]*chunk.Chunk {
	ldb, err := leveldb.OpenFile(src+"/db", &opt.Options{ReadOnly: true})
	if err != nil {
		panic(err)
	}
	defer ldb.Close()
	minCh, maxCh := minX>>4, maxX>>4
	minCz, maxCz := minZ>>4, maxZ>>4
	subs := map[key]map[byte][]byte{}
	bios := map[key][]byte{}
	it := ldb.NewIterator(nil, nil)
	for it.Next() {
		k := it.Key()
		if len(k) < 9 {
			continue
		}
		p := key{int32(binary.LittleEndian.Uint32(k[0:])), int32(binary.LittleEndian.Uint32(k[4:]))}
		if int(p[0]) < minCh || int(p[0]) > maxCh || int(p[1]) < minCz || int(p[1]) > maxCz {
			continue
		}
		if len(k) == 10 && k[8] == '/' {
			if subs[p] == nil {
				subs[p] = map[byte][]byte{}
			}
			subs[p][k[9]] = append([]byte(nil), it.Value()...)
		} else if len(k) == 9 && k[8] == '+' {
			if v := it.Value(); len(v) > 512 {
				bios[p] = append([]byte(nil), v[512:]...)
			}
		}
	}
	it.Release()
	n := (rng.Height()>>4) + 1
	out := map[key]*chunk.Chunk{}
	for p, sub := range subs {
		arr := make([][]byte, n)
		for i := range arr {
			arr[i] = sub[byte(i+(rng[0]>>4))]
		}
		c, err := chunk.DiskDecode(reg, chunk.SerialisedData{SubChunks: arr, Biomes: bios[p]}, rng)
		if err != nil {
			fmt.Printf("  区块 %v 解码失败: %v\n", p, err)
			continue
		}
		out[p] = c
	}
	return out
}

func flood(occ map[key]bool, start key, sx, sz int) map[key]bool {
	if !occ[start] {
		best := int64(1) << 62
		for p := range occ {
			if !occ[p] {
				continue
			}
			dx, dz := int64(int(p[0])*16+8-sx), int64(int(p[1])*16+8-sz)
			if d := dx*dx + dz*dz; d < best {
				best, start = d, p
			}
		}
	}
	seen := map[key]bool{start: true}
	queue := []key{start}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range []key{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := key{p[0] + d[0], p[1] + d[1]}
			if seen[n] || !occ[n] {
				continue
			}
			seen[n] = true
			queue = append(queue, n)
		}
	}
	return seen
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func printView(occ map[key]bool, chunks map[key]*chunk.Chunk, cx, cz, rad int) {
	step, _ := strconv.Atoi(os.Getenv("STEP"))
	if step <= 0 {
		step = 2
	}
	minYView, _ := strconv.Atoi(os.Getenv("MINY"))
	fmt.Printf("俯视图 每格=%d 方块  x %d..%d（从左到右）  z %d..%d（从下到上）\n", step, cx-rad, cx+rad, cz-rad, cz+rad)
	for gz := cz + rad; gz >= cz-rad; gz -= step {
		line, _ := "", 0
		_ = line
		out := ""
		for gx := cx - rad; gx <= cx+rad; gx += step {
			ch := ' '
			if c, ok := chunks[key{int32(gx) >> 4, int32(gz) >> 4}]; ok {
				for y := rng.Max(); y >= max(rng.Min(), minYView); y-- {
					rid := c.Block(uint8(gx&15), int16(y), uint8(gz&15), 0)
					if isAir(rid) {
						continue
					}
					n := name(rid)
					if os.Getenv("FILTER") == "color" {
						ok := false
						for _, sub := range []string{"_wool", "_concrete", "_terracotta"} {
							for i := 0; i+len(sub) <= len(n); i++ {
								if n[i:i+len(sub)] == sub {
									ok = true
								}
							}
						}
						if !ok {
							continue
						}
						ch = 'W'
						break
					}
					ch = glyph(n)
					break
				}
			}
			out += string(ch)
		}
		fmt.Printf("z=%5d |%s|\n", gz, out)
	}
}

func renderPNG(chunks map[key]*chunk.Chunk, out string, minX, maxX, minZ, maxZ int) {
	scale, _ := strconv.Atoi(os.Getenv("SCALE"))
	if scale <= 0 {
		scale = 1
	}
	w, h := (maxX-minX+1)*scale, (maxZ-minZ+1)*scale
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cache := map[uint32]color.RGBA{}
	for gx := minX; gx <= maxX; gx++ {
		for gz := minZ; gz <= maxZ; gz++ {
			c, ok := chunks[key{int32(gx) >> 4, int32(gz) >> 4}]
			if !ok {
				continue
			}
			for y := rng.Max(); y >= rng.Min(); y-- {
				rid := c.Block(uint8(gx&15), int16(y), uint8(gz&15), 0)
				if isAir(rid) {
					continue
				}
				if os.Getenv("SKIPBARRIER") == "1" && name(rid) == "minecraft:barrier" {
					continue
				}
				col, ok := cache[rid]
				if !ok {
					col = blockColor(name(rid))
					cache[rid] = col
				}
				// 用高度做一点明暗变化，看出地形起伏
				shade := float64(y-rng.Min())/float64(rng.Height())
				f := 0.45 + 0.55*shade
				c2 := color.RGBA{uint8(float64(col.R) * f), uint8(float64(col.G) * f), uint8(float64(col.B) * f), 255}
				px, py := (gx-minX)*scale, (maxZ-gz)*scale
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						img.Set(px+dx, py+dy, c2)
					}
				}
				break
			}
		}
	}
	f, err := os.Create(out)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
	fmt.Printf("预览图已写入 %s（%dx%d 像素，1 像素=1 方块）\n", out, maxX-minX+1, maxZ-minZ+1)
}

var woolColors = map[string]color.RGBA{
	"white":       {235, 236, 236, 255},
	"orange":      {240, 118, 19, 255},
	"magenta":     {189, 68, 179, 255},
	"light_blue":  {58, 175, 217, 255},
	"yellow":      {248, 198, 39, 255},
	"lime":        {112, 185, 25, 255},
	"pink":        {237, 141, 172, 255},
	"gray":        {62, 68, 71, 255},
	"light_gray":  {142, 142, 135, 255},
	"cyan":        {21, 137, 145, 255},
	"purple":      {121, 42, 172, 255},
	"blue":        {53, 57, 157, 255},
	"green":       {117, 168, 39, 255},
	"brown":       {114, 71, 40, 255},
	"red":         {160, 39, 34, 255},
	"black":       {20, 21, 25, 255},
}

func blockColor(n string) color.RGBA {
	has := func(subs ...string) bool {
		for _, sub := range subs {
			for i := 0; i+len(sub) <= len(n); i++ {
				if n[i:i+len(sub)] == sub {
					return true
				}
			}
		}
		return false
	}
	switch {
	case n == "minecraft:water":
		return color.RGBA{60, 120, 220, 255}
	case has("grass_block"):
		return color.RGBA{110, 175, 90, 255}
	case has("leaves"):
		return color.RGBA{60, 130, 60, 255}
	case has("log", "wood", "planks"):
		return color.RGBA{150, 110, 70, 255}
	case has("dirt", "podzol"):
		return color.RGBA{130, 95, 70, 255}
	case has("sand"):
		return color.RGBA{225, 215, 170, 255}
	case has("diorite", "calcite", "tuff", "basalt", "blackstone", "granite"):
		return color.RGBA{155, 155, 158, 255}
	case has("short_grass", "tall_grass", "fern", "vine"):
		return color.RGBA{90, 165, 70, 255}
	case has("dandelion", "poppy", "bluet", "daisy", "tulip", "flower", "allium", "cornflower"):
		return color.RGBA{240, 220, 90, 255}
	case has("stone", "cobble", "andesite", "gravel", "deepslate"):
		return color.RGBA{140, 140, 145, 255}
	case has("quartz", "wool"):
		return color.RGBA{235, 235, 230, 255}
	case has("concrete"):
		return color.RGBA{200, 200, 200, 255}
	case has("glass"):
		return color.RGBA{190, 215, 235, 255}
	case has("_wool", "_concrete", "_terracotta", "_stained_glass"):
		for cname, col := range woolColors {
			if has(cname) {
				return col
			}
		}
	case has("redstone", "brick"):
		return color.RGBA{170, 80, 70, 255}
	case has("iron", "copper", "gold"):
		return color.RGBA{180, 180, 150, 255}
	}
	return color.RGBA{255, 60, 255, 255} // 没归类的方块用洋红标出来
}

var nameCache = map[uint32]string{}

func name(rid uint32) string {
	if v, ok := nameCache[rid]; ok {
		return v
	}
	n, _, _ := reg.RuntimeIDToState(rid)
	nameCache[rid] = n
	return n
}

var airCache = map[uint32]bool{}

func isAir(rid uint32) bool {
	if v, ok := airCache[rid]; ok {
		return v
	}
	airCache[rid] = name(rid) == "minecraft:air"
	return airCache[rid]
}

var nsCache = map[uint32]bool{}

func nonSolid(rid uint32) bool {
	if v, ok := nsCache[rid]; ok {
		return v
	}
	switch name(rid) {
	case "minecraft:water", "minecraft:flowing_water", "minecraft:lava", "minecraft:flowing_lava",
		"minecraft:barrier", "minecraft:light_block", "minecraft:structure_void":
		nsCache[rid] = true
	default:
		nsCache[rid] = false
	}
	return nsCache[rid]
}

func glyph(n string) rune {
	switch n {
	case "minecraft:water", "minecraft:flowing_water":
		return '~'
	case "minecraft:lava", "minecraft:flowing_lava":
		return '!'
	}
	s := n
	has := func(subs ...string) bool {
		for _, sub := range subs {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("leaves", "log", "wood", "sapling", "grass", "fern", "vine", "flower", "tulip", "rose", "azalea", "bamboo", "cactus", "mushroom", "lily"):
		return 'T'
	case has("grass_block", "dirt", "podzol", "mycelium", "farmland", "moss"):
		return 'g'
	case has("stone", "cobble", "deepslate", "andesite", "diorite", "granite", "tuff", "gravel", "sand", "clay", "brick", "quartz", "concrete", "terracotta", "wool", "planks", "slab", "stairs", "glass", "iron", "copper", "gold", "snow", "ice", "obsidian", "netherrack", "basalt", "prismarine", "sandstone"):
		return '#'
	}
	return 'o'
}
