package main

import (
	"context"
	"fmt"
	"sort"
	"time"

	"os"

	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	addr := "127.0.0.1:19132"
	if len(os.Args) > 1 {
		addr = os.Args[1]
	}
	conn, err := minecraft.Dialer{EnableClientCache: false}.DialContext(ctx, "raknet", addr)
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	if err := conn.DoSpawnContext(ctx); err != nil {
		panic(err)
	}
	stats := map[string]int{}
	events := map[int32]int{}
	go func() {
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			name := fmt.Sprintf("%T", pk)
			stats[name]++
			switch p := pk.(type) {
			case *packet.AvailableActorIdentifiers:
				fmt.Printf("[实体标识] 长度=%d\n", len(p.SerialisedEntityIdentifiers))
			case *packet.LevelEvent:
				events[p.EventType]++
			case *packet.SetActorData:
				fmt.Printf("[实体数据] 实体=%d 字段数=%d\n", p.EntityRuntimeID, len(p.EntityMetadata))
			case *packet.UpdateAttributes:
				fmt.Printf("[属性] 实体=%d 属性数=%d\n", p.EntityRuntimeID, len(p.Attributes))
			}
		}
	}()
	time.Sleep(12 * time.Second)
	var names []string
	for n := range stats {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Println("=== 包类型 ===")
	for _, n := range names {
		fmt.Printf("  %4d  %s\n", stats[n], n)
	}
	fmt.Println("=== LevelEvent 事件 ID ===")
	for id, n := range events {
		fmt.Printf("  %4d  id=%d\n", n, id)
	}
}
