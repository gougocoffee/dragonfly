package main

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	conn, err := minecraft.Dialer{EnableClientCache: false}.DialContext(ctx, "raknet", "127.0.0.1:19132")
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	if err := conn.DoSpawnContext(ctx); err != nil {
		panic(err)
	}
	go func() {
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			switch p := pk.(type) {
			case *packet.Text:
				fmt.Printf("[聊天] %s\n", p.Message)
			case *packet.Disconnect:
				fmt.Printf("[断开] %s\n", p.Message)
			case *packet.MovePlayer:
				fmt.Printf("[移动] id=%d 位置=%.1f %.1f %.1f mode=%d\n", p.EntityRuntimeID, p.Position[0], p.Position[1], p.Position[2], p.Mode)
			}
		}
	}()
	time.Sleep(3 * time.Second)
	for _, c := range []string{"worlds", "tp 游戏房间等待大厅 2081 24 1941"} {
		err := conn.WritePacket(&packet.CommandRequest{
			CommandLine:   c,
			CommandOrigin: protocol.CommandOrigin{Origin: protocol.CommandOriginPlayer, UUID: uuid.New(), RequestID: ""},
		})
		fmt.Printf("[发送] %q err=%v\n", c, err)
		time.Sleep(2 * time.Second)
	}
	time.Sleep(6 * time.Second)
	fmt.Println("done")
}
