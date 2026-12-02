package main

import (
	"fmt"
	"os"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/mcdb"
)

func main() {
	dir := os.Args[1]
	db, err := mcdb.Open(dir)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	s := db.Settings()
	fmt.Printf("世界名=%q 出生点=%v 时间=%d 时间循环=%v 天气循环=%v 默认模式=%v\n",
		s.Name, s.Spawn, s.Time, s.TimeCycle, s.WeatherCycle, s.DefaultGameMode)
	ch := world.ChunkPos{int32(s.Spawn.X()) >> 4, int32(s.Spawn.Z()) >> 4}
	col, err := db.LoadColumn(ch, world.Overworld)
	if err != nil {
		panic(err)
	}
	fmt.Printf("出生点所在区块 %v 已加载，范围=%v\n", ch, col.Chunk.Range())
	reg := world.DefaultBlockRegistry
	reg.Finalize()
	sp := s.Spawn
	for dy := -2; dy <= 2; dy++ {
		rid := col.Chunk.Block(uint8(sp.X()&15), int16(sp.Y()+dy), uint8(sp.Z()&15), 0)
		n, _, _ := reg.RuntimeIDToState(rid)
		fmt.Printf("  出生点 %+d 格 = %s\n", dy, n)
	}
	// 抽查群系
	for _, bx := range []uint8{0, 8, 15} {
		for _, by := range []int16{-60, 0, 24, 40, 60, 200} {
			fmt.Printf("  群系 区块(0,0) x=%d y=%d = %d\n", bx, by, col.Chunk.Biome(bx, by, 7))
		}
	}
	// 抽查四周 8 个方向的落脚点都是不是空气
	air := 0
	for _, d := range []cube.Pos{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}, {2, 0, 2}, {-2, 0, -2}} {
		p := sp.Add(d)
		c2 := world.ChunkPos{int32(p.X()) >> 4, int32(p.Z()) >> 4}
		col2, err := db.LoadColumn(c2, world.Overworld)
		if err != nil {
			fmt.Printf("  区块 %v 加载失败: %v\n", c2, err)
			continue
		}
		rid := col2.Chunk.Block(uint8(p.X()&15), int16(p.Y()), uint8(p.Z()&15), 0)
		n, _, _ := reg.RuntimeIDToState(rid)
		if n == "minecraft:air" {
			air++
		}
		fmt.Printf("  偏移 %v 身体位置 = %s\n", d, n)
	}
	fmt.Printf("身体周围空气格数=%d\n", air)
}
