package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/df-mc/dragonfly/server/world/mcdb"
	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
)

var reg = world.DefaultBlockRegistry
var rng = world.Overworld.Range()

type key = [2]int32

var airCache = map[uint32]bool{}

func isAir(rid uint32) bool {
	if v, ok := airCache[rid]; ok {
		return v
	}
	n, _, _ := reg.RuntimeIDToState(rid)
	airCache[rid] = n == "minecraft:air"
	return airCache[rid]
}

func positions(dir string) []key {
	ldb, err := leveldb.OpenFile(dir+"/db", &opt.Options{ReadOnly: true})
	if err != nil {
		panic(err)
	}
	defer ldb.Close()
	set := map[key]bool{}
	it := ldb.NewIterator(nil, nil)
	for it.Next() {
		k := it.Key()
		if len(k) < 9 {
			continue
		}
		set[key{int32(binary.LittleEndian.Uint32(k[0:])), int32(binary.LittleEndian.Uint32(k[4:]))}] = true
	}
	it.Release()
	out := make([]key, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][1] != out[j][1] {
			return out[i][1] < out[j][1]
		}
		return out[i][0] < out[j][0]
	})
	return out
}

func bboxStr(minX, maxX, minZ, maxZ int) string {
	return fmt.Sprintf("x=%d..%d z=%d..%d", minX, maxX, minZ, maxZ)
}

func main() {
	mode := os.Getenv("MODE")
	if mode == "" {
		mode = "scan"
	}
	if len(os.Args) < 2 {
		fmt.Println("用法: wcopy <世界目录> [目标目录]   MODE=scan|copy")
		return
	}
	src := os.Args[1]
	reg.Finalize()

	pos := positions(src)
	db, err := mcdb.Open(src)
	if err != nil {
		panic(err)
	}

	// 读一遍，统计占用与连通块
	type info struct{ blocks int }
	occ := map[key]info{}
	for _, p := range pos {
		col, err := db.LoadColumn(world.ChunkPos{p[0], p[1]}, world.Overworld)
		if err != nil {
			continue
		}
		n := 0
		minY, maxY := 1<<30, -1<<30
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := rng.Min(); y <= rng.Max(); y++ {
					if rid := col.Chunk.Block(uint8(x), int16(y), uint8(z), 0); !isAir(rid) {
						n++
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
		if n > 0 {
			occ[p] = info{blocks: n}
			_ = minY
			_ = maxY
		}
	}

	if mode == "scan" {
		// 连通块（8 邻域）
		seen := map[key]bool{}
		var comps [][]key
		for p := range occ {
			if seen[p] {
				continue
			}
			seen[p] = true
			queue := []key{p}
			var comp []key
			for len(queue) > 0 {
				q := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				comp = append(comp, q)
				for dx := int32(-1); dx <= 1; dx++ {
					for dz := int32(-1); dz <= 1; dz++ {
						nb := key{q[0] + dx, q[1] + dz}
						if _, ok := occ[nb]; ok && !seen[nb] {
							seen[nb] = true
							queue = append(queue, nb)
						}
					}
				}
			}
			comps = append(comps, comp)
		}
		sort.Slice(comps, func(i, j int) bool { return len(comps[i]) > len(comps[j]) })
		total := 0
		for _, comp := range comps {
			minX, maxX, minZ, maxZ, blocks := 1<<30, -1<<30, 1<<30, -1<<30, 0
			for _, p := range comp {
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
				blocks += occ[p].blocks
			}
			total += blocks
			fmt.Printf("连通块 %d 区块 %s 方块=%d\n", len(comp), bboxStr(minX, maxX, minZ, maxZ), blocks)
		}
		fmt.Printf("合计 %d 个连通块，%d 个区块有方块，方块总数 %d\n", len(comps), len(occ), total)
		db.Close()
		return
	}

	// copy 模式
	if len(os.Args) < 3 {
		panic("copy 模式需要目标目录")
	}
	dst := os.Args[2]
	worldName := "新世界"
	if len(os.Args) > 3 {
		worldName = os.Args[3]
	}
	var exMinX, exMaxX, exMinZ, exMaxZ = 1<<30, -1<<30, 1<<30, -1<<30
	if v := os.Getenv("EXCLUDE"); v != "" {
		parts := strings.Split(v, ",")
		if len(parts) != 4 {
			panic("EXCLUDE 需要 minX,maxX,minZ,maxZ")
		}
		exMinX, _ = strconv.Atoi(parts[0])
		exMaxX, _ = strconv.Atoi(parts[1])
		exMinZ, _ = strconv.Atoi(parts[2])
		exMaxZ, _ = strconv.Atoi(parts[3])
	}
	settings := db.Settings()

	_ = os.MkdirAll(dst, 0o755)
	out, err := mcdb.Open(dst)
	if err != nil {
		panic(err)
	}
	copied, skipped, blocks := 0, 0, 0
	for p := range occ {
		cx, cz := int(p[0])*16, int(p[1])*16
		if exMinX <= 1<<29 && cx+15 >= exMinX && cx <= exMaxX && cz+15 >= exMinZ && cz <= exMaxZ {
			skipped++
			continue
		}
		col, err := db.LoadColumn(world.ChunkPos{p[0], p[1]}, world.Overworld)
		if err != nil {
			panic(err)
		}
		if err := out.StoreColumn(world.ChunkPos{p[0], p[1]}, world.Overworld, col); err != nil {
			panic(err)
		}
		copied++
		blocks += occ[p].blocks
	}
	s := out.Settings()
	s.Name = worldName
	if v := os.Getenv("SPAWN"); v != "" {
		parts := strings.Split(v, ",")
		if len(parts) == 3 {
			x, _ := strconv.Atoi(parts[0])
			y, _ := strconv.Atoi(parts[1])
			z, _ := strconv.Atoi(parts[2])
			s.Spawn = cube.Pos{x, y, z}
		}
	} else {
		s.Spawn = settings.Spawn
	}
	if os.Getenv("KEEP_TIME") != "1" {
		s.Time = 6000
		s.TimeCycle = false
		s.WeatherCycle = false
	}
	out.SaveSettings(s)
	out.Close()
	db.Close()
	fmt.Printf("已写入 %s：世界名 %q 出生点 %v，复制区块 %d，跳过 %d，方块 %d\n",
		dst, worldName, s.Spawn, copied, skipped, blocks)
	_ = chunk.Column{}
}
