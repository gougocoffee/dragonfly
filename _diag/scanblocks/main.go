package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"sort"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
)

func main() {
	dir := os.Args[1]
	reg := world.DefaultBlockRegistry
	reg.Finalize()
	rng := world.Overworld.Range()

	ldb, err := leveldb.OpenFile(dir+"/db", &opt.Options{ReadOnly: true})
	if err != nil {
		panic(err)
	}
	type key = [2]int32
	subs := map[key]map[byte][]byte{}
	bios := map[key][]byte{}
	it := ldb.NewIterator(nil, nil)
	for it.Next() {
		k := it.Key()
		if len(k) < 9 {
			continue
		}
		p := key{int32(binary.LittleEndian.Uint32(k[0:])), int32(binary.LittleEndian.Uint32(k[4:]))}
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
	ldb.Close()

	n := (rng.Height() >> 4) + 1
	counts := map[string]int{}
	unknown := map[uint32]int{}

	var posList []key
	for p := range subs {
		posList = append(posList, p)
	}
	sort.Slice(posList, func(a, b int) bool {
		if posList[a][0] != posList[b][0] {
			return posList[a][0] < posList[b][0]
		}
		return posList[a][1] < posList[b][1]
	})

	for _, p := range posList {
		arr := make([][]byte, n)
		for i := range arr {
			arr[i] = subs[p][byte(i+(rng[0]>>4))]
		}
		c, err := chunk.DiskDecode(reg, chunk.SerialisedData{SubChunks: arr, Biomes: bios[p]}, rng)
		if err != nil {
			fmt.Printf("区块 %v 解码失败: %v\n", p, err)
			continue
		}
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := rng[0]; y <= rng[1]; y++ {
					rid := c.Block(uint8(x), int16(y), uint8(z), 0)
					name, _, ok := reg.RuntimeIDToState(rid)
					if !ok || name == "" {
						unknown[rid]++
						continue
					}
					counts[name]++
				}
			}
		}
	}

	total := 0
	for _, v := range counts {
		total += v
	}
	for _, v := range unknown {
		total += v
	}
	fmt.Printf("区块数=%d 方块总数=%d\n", len(posList), total)

	if len(unknown) > 0 {
		fmt.Println("=== 无法识别的方块 RID（高危，可能导致客户端 Block 崩溃）===")
		for rid, v := range unknown {
			fmt.Printf("  RID=%d 数量=%d\n", rid, v)
		}
	} else {
		fmt.Println("=== 无可识别失败的方块 RID ===")
	}

	type kv struct {
		name string
		n    int
	}
	var list []kv
	for name, v := range counts {
		list = append(list, kv{name, v})
	}
	sort.Slice(list, func(a, b int) bool { return list[a].n > list[b].n })
	fmt.Println("=== 方块统计 ===")
	for _, v := range list {
		fmt.Printf("  %6d  %s\n", v.n, v.name)
	}
}
