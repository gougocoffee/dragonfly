package main

import (
	"os"
	"context"
	"fmt"
	"time"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, err := minecraft.Dialer{EnableClientCache: false}.DialContext(ctx, "raknet", "127.0.0.1:19132")
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	if err := conn.DoSpawnContext(ctx); err != nil {
		panic(err)
	}
	done := make(chan struct{})
	go func() {
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			switch p := pk.(type) {
			case *packet.BiomeDefinitionList:
				for _, d := range p.BiomeDefinitions {
					if d.BiomeID == 21 && int(d.NameIndex) < len(p.StringList) {
						fmt.Printf("[群系定义] id21 名称=%s 温度=%.2f 降水=%.2f\n", p.StringList[d.NameIndex], d.Temperature, d.Downfall)
					}
				}
				f, _ := os.Create("/tmp/biomes.txt")
				for _, d := range p.BiomeDefinitions {
					if int(d.NameIndex) < len(p.StringList) {
						fmt.Fprintf(f, "%d\t%s\t%.2f\t%.2f\n", d.BiomeID, p.StringList[d.NameIndex], d.Temperature, d.Downfall)
					}
				}
				f.Close()
				fmt.Printf("[群系定义] 共 %d 条\n", len(p.BiomeDefinitions))
			case *packet.Text:
				fmt.Printf("[聊天] %s\n", p.Message)
			case *packet.MovePlayer:
				fmt.Printf("[位置] %.1f %.1f %.1f\n", p.Position[0], p.Position[1], p.Position[2])
			case *packet.LevelChunk:
				if p.Position.X() == 0 && p.Position.Z() == 0 && len(p.RawPayload) > 16 {
					fmt.Printf("[区块] (0,0) SubChunkCount=%d payload=%d 字节\n", p.SubChunkCount, len(p.RawPayload))
					reg := world.DefaultBlockRegistry
					reg.Finalize()
					ch, derr := chunk.NetworkDecode(reg, p.RawPayload, int(p.SubChunkCount), world.Overworld.Range())
					if derr != nil {
						fmt.Printf("  解码失败: %v\n", derr)
					} else {
						for _, y := range []int16{-64, -40, 0, 20, 24, 40, 60, 120, 200} {
							fmt.Printf("  客户端收到的群系 y=%d -> %d\n", y, ch.Biome(0, y, 0))
						}
					}
					select {
					case <-done:
					default:
						close(done)
					}
				}
			}
		}
	}()
	time.Sleep(2 * time.Second)
	_ = conn.WritePacket(&packet.CommandRequest{
		CommandLine:   "/tp 游戏房间等待大厅 0 25 0",
		CommandOrigin: protocol.CommandOrigin{Origin: protocol.CommandOriginPlayer, UUID: uuid.New(), RequestID: ""},
	})
	select {
	case <-done:
	case <-time.After(12 * time.Second):
		fmt.Println("没等到 (0,0) 区块")
	}
	// 第二段：飞到远离建筑的坐标，看是不是虚空（站不住会一直往下掉）
	_ = conn.WritePacket(&packet.CommandRequest{
		CommandLine:   "/tp 0 25 0",
		CommandOrigin: protocol.CommandOrigin{Origin: protocol.CommandOriginPlayer, UUID: uuid.New(), RequestID: ""},
	})
	time.Sleep(6 * time.Second)
}

// parseChunk 手工走一遍 Dragonfly 的区块载荷：先 SubChunkCount 个子区块，再是群系存储。
func parseChunk(p *packet.LevelChunk) {
	buf := p.RawPayload
	off := 0
	for i := uint32(0); i < p.SubChunkCount; i++ {
		var ok bool
		off, ok = skipStorage(buf, off)
		if !ok {
			fmt.Printf("  子区块 %d 解析失败 off=%d\n", i, off)
			return
		}
	}
	// 群系存储
	for i := 0; i < 25; i++ {
		var pal []int
		var ok bool
		off, pal, ok = readStorage(buf, off)
		if !ok {
			fmt.Printf("  群系存储 %d 解析失败 off=%d\n", i, off)
			return
		}
		if i < 3 || i >= 21 {
			fmt.Printf("  群系存储 %d 调色板=%v\n", i, pal)
		}
	}
}

func skipStorage(buf []byte, off int) (int, bool) {
	off, _, ok := readStorage(buf, off)
	return off, ok
}

func readStorage(buf []byte, off int) (int, []int, bool) {
	if off >= len(buf) {
		return off, nil, false
	}
	version := buf[off]
	off++
	_ = version
	if off >= len(buf) {
		return off, nil, false
	}
	nStorages := int(buf[off])
	off++
	if off >= len(buf) {
		return off, nil, false
	}
	y := buf[off]
	off++
	_ = y
	var pal []int
	for s := 0; s < nStorages; s++ {
		if off >= len(buf) {
			return off, nil, false
		}
		header := buf[off]
		if header == 0xff { // 0x7f<<1 | 1，与上一层相同
			off++
			continue
		}
		bits := int(header >> 1)
		off++
		off += 4096 * 4 // 索引
		if off > len(buf) {
			return off, nil, false
		}
		// 调色板：varint 数量 + 每项 varint
		n, o := readVarint(buf, off)
		off = o
		pal = pal[:0]
		for k := 0; k < int(n); k++ {
			v, o := readVarint(buf, off)
			off = o
			pal = append(pal, int(v))
		}
		_ = bits
	}
	return off, pal, true
}

func readVarint(buf []byte, off int) (uint32, int) {
	var v uint32
	var shift uint
	for {
		if off >= len(buf) {
			return 0, off
		}
		b := buf[off]
		off++
		v |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			return v, off
		}
		shift += 7
	}
}
