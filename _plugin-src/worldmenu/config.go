package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
)

// config 是 worldmenu 的配置，落在 plugins/worldmenu/config.json。
type config struct {
	// MenuItemSlot 是菜单钟默认放进的快捷栏格子（0-8）。
	MenuItemSlot int `json:"menuItemSlot"`
	// MenuTitle / MenuBody 是表单的标题和说明文字。
	MenuTitle string `json:"menuTitle"`
	MenuBody  string `json:"menuBody"`
	// WorldsDir 是附加世界目录，下面的每个子文件夹都会被加载成一个世界。
	WorldsDir string `json:"worldsDir"`
	// AutoLoadWorlds 为真时自动扫描 WorldsDir 下的所有子文件夹。
	AutoLoadWorlds bool `json:"autoLoadWorlds"`
	// IncludeVanillaDimensions 为真时，把下界和末地也列进菜单。
	IncludeVanillaDimensions bool `json:"includeVanillaDimensions"`
	// Worlds 是手动指定的世界（可以指到 WorldsDir 外面）。
	Worlds []worldConfig `json:"worlds"`
	// LockDay / LockWeather 开发阶段常用：锁定永久白天 + 晴天。
	LockDay     bool `json:"lockDay"`
	LockWeather bool `json:"lockWeather"`
	// DayTime 是锁定的时间（0=日出, 6000=正午, 12000=日落, 18000=午夜）。
	DayTime int `json:"dayTime"`
	// ShowCoordinates 为真时，玩家进服和传送后自动打开左上角坐标显示。
	ShowCoordinates bool `json:"showCoordinates"`
	// VoidWorlds 里列出的世界不用超平坦补地，缺区块直接是虚空（做大厅/空岛用）。
	VoidWorlds []string `json:"voidWorlds"`
	// DisplayNames / Icons 按世界名覆盖显示名与按钮图标。
	DisplayNames map[string]string `json:"displayNames"`
	Icons        map[string]string `json:"icons"`
}

// worldConfig 是手动登记的一个世界。
type worldConfig struct {
	Dir   string `json:"dir"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Icon  string `json:"icon"`
	Group string `json:"group"`
}

func defaultConfig() config {
	return config{
		MenuItemSlot:   8,
		MenuTitle:      "§l§b世界传送",
		MenuBody:       "§r§7点下面的按钮直接传送。\n§8手里的钟右键空中或方块也能打开这个菜单。",
		WorldsDir:      "worlds",
		AutoLoadWorlds: true,
		LockDay:        true,
		LockWeather:    true,
		DayTime:        6000,
		ShowCoordinates: true,
		Worlds:         []worldConfig{},
		DisplayNames: map[string]string{
			"World": "§a主世界",
			"world": "§a主世界",
		},
		Icons: map[string]string{},
	}
}

// loadConfig 读配置，不存在时写一份默认配置出去，方便直接在文件里改。
func loadConfig(log *slog.Logger, dir string) config {
	path := filepath.Join(dir, "config.json")
	c := defaultConfig()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if data, mErr := json.MarshalIndent(c, "", "  "); mErr == nil {
			if wErr := os.WriteFile(path, data, 0o644); wErr != nil {
				log.Warn("写入默认配置失败", "err", wErr)
			}
		}
		return c
	}
	if err != nil {
		log.Warn("读取配置失败，使用默认配置", "err", err)
		return c
	}
	if err := json.Unmarshal(b, &c); err != nil {
		log.Error("配置格式错误，使用默认配置", "err", err)
		return defaultConfig()
	}
	if c.WorldsDir == "" {
		c.WorldsDir = "worlds"
	}
	if c.MenuTitle == "" {
		c.MenuTitle = "§l§b世界传送"
	}
	if c.MenuItemSlot < 0 || c.MenuItemSlot > 8 {
		c.MenuItemSlot = 8
	}
	if c.LockDay || c.LockWeather {
		if c.DayTime < 0 || c.DayTime > 24000 {
			c.DayTime = 6000
		}
	}
	if c.DisplayNames == nil {
		c.DisplayNames = map[string]string{}
	}
	if c.Icons == nil {
		c.Icons = map[string]string{}
	}
	return c
}
