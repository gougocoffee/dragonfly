package main

import (
	"bytes"
	"fmt"
	"os"
	"sort"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func main() {
	ldb, err := leveldb.OpenFile(os.Args[1]+"/db", &opt.Options{ReadOnly: true})
	if err != nil {
		panic(err)
	}
	defer ldb.Close()
	count := map[string]int{}
	otherTags := map[byte]int{}
	it := ldb.NewIterator(nil, nil)
	for it.Next() {
		k := it.Key()
		if len(k) < 9 {
			continue
		}
		tag := k[len(k)-1]
		if tag != '1' {
			otherTags[tag]++
			continue
		}
		buf := bytes.NewBuffer(it.Value())
		dec := nbt.NewDecoderWithEncoding(buf, nbt.LittleEndian)
		for buf.Len() != 0 {
			m := map[string]any{}
			if err := dec.Decode(&m); err != nil {
				fmt.Println("NBT 解码失败:", err)
				break
			}
			id, _ := m["id"].(string)
			count[id]++
		}
	}
	fmt.Println("=== 方块实体 id 统计 ===")
	var ids []string
	for id := range count {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		fmt.Printf("  %4d  %s\n", count[id], id)
	}
	fmt.Println("=== 其他 tag ===")
	for t, n := range otherTags {
		fmt.Printf("  %4d  tag=%q\n", n, rune(t))
	}
}
