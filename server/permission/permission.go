// Package permission implements the four Bedrock player permission roles:
// visitor, member, operator and custom. Roles are stored in a JSON file so
// they survive restarts, and each role maps to a set of abilities that the
// server uses to restrict building, mining, interacting and attacking.
package permission

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Level is a player permission level. The zero value is LevelMember so that
// players are members unless a role is explicitly assigned.
type Level uint8

const (
	// LevelMember is the default role: can build, mine, interact and fight.
	LevelMember Level = iota
	// LevelVisitor can explore but cannot interact with blocks, items or entities.
	LevelVisitor
	// LevelOperator can do everything a member can, plus operator commands and teleport.
	LevelOperator
	// LevelCustom has a manually configured set of abilities.
	LevelCustom
)

// String returns the English name of the level, as used in the permission file.
func (l Level) String() string {
	switch l {
	case LevelVisitor:
		return "visitor"
	case LevelOperator:
		return "operator"
	case LevelCustom:
		return "custom"
	default:
		return "member"
	}
}

// Name returns the Chinese name of the level, used in command feedback.
func (l Level) Name() string {
	switch l {
	case LevelVisitor:
		return "访客"
	case LevelOperator:
		return "操作员"
	case LevelCustom:
		return "自定义"
	default:
		return "成员"
	}
}

// ParseLevel parses a level by its English or Chinese name.
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "visitor", "访客":
		return LevelVisitor, true
	case "member", "成员":
		return LevelMember, true
	case "operator", "op", "操作员":
		return LevelOperator, true
	case "custom", "自定义":
		return LevelCustom, true
	}
	return LevelMember, false
}

// Ability is a single permission ability. Its bits deliberately mirror the
// vanilla permission screen abilities.
type Ability uint32

const (
	AbilityBuild Ability = 1 << iota
	AbilityMine
	AbilityDoorsAndSwitches
	AbilityOpenContainers
	AbilityAttackPlayers
	AbilityAttackMobs
	AbilityOperatorCommands
	AbilityInvisible
	AbilityTeleport
)

const (
	// MemberAbilities is the ability set of the member role.
	MemberAbilities = AbilityBuild | AbilityMine | AbilityDoorsAndSwitches | AbilityOpenContainers | AbilityAttackPlayers | AbilityAttackMobs
	// OperatorAbilities is the ability set of the operator role.
	OperatorAbilities = MemberAbilities | AbilityOperatorCommands | AbilityInvisible | AbilityTeleport
)

type abilityName struct {
	ability Ability
	name    string
	aliases []string
}

var abilityNames = []abilityName{
	{AbilityBuild, "build", []string{"建造"}},
	{AbilityMine, "mine", []string{"挖掘"}},
	{AbilityDoorsAndSwitches, "doorsandswitches", []string{"doors", "使用门和开关"}},
	{AbilityOpenContainers, "opencontainers", []string{"containers", "打开容器"}},
	{AbilityAttackPlayers, "attackplayers", []string{"攻击玩家"}},
	{AbilityAttackMobs, "attackmobs", []string{"攻击生物"}},
	{AbilityOperatorCommands, "operatorcommands", []string{"op", "操作员命令"}},
	{AbilityInvisible, "invisible", []string{"隐形", "变为隐形"}},
	{AbilityTeleport, "teleport", []string{"传送", "使用传送"}},
}

// Has returns true if all abilities in b are present in a.
func (a Ability) Has(b Ability) bool { return a&b == b }

// Names returns the canonical names of the abilities in a, sorted.
func (a Ability) Names() []string {
	names := make([]string, 0, len(abilityNames))
	for _, n := range abilityNames {
		if a.Has(n.ability) {
			names = append(names, n.name)
		}
	}
	return names
}

// ParseAbility parses an ability by its canonical name, an alias or its
// Chinese name.
func ParseAbility(s string) (Ability, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, n := range abilityNames {
		if s == n.name {
			return n.ability, true
		}
		for _, alias := range n.aliases {
			if s == alias {
				return n.ability, true
			}
		}
	}
	return 0, false
}

// Role is a permission role assigned to a player.
type Role struct {
	Level Level
	// Custom holds the abilities used when Level is LevelCustom.
	Custom Ability
}

// NewRole returns a role for the level passed. Custom roles start with the
// member ability set so that abilities can be toggled one by one.
func NewRole(l Level) Role {
	if l == LevelCustom {
		return Role{Level: LevelCustom, Custom: MemberAbilities}
	}
	return Role{Level: l}
}

// Abilities returns the effective ability set of the role.
func (r Role) Abilities() Ability {
	switch r.Level {
	case LevelVisitor:
		return 0
	case LevelOperator:
		return OperatorAbilities
	case LevelCustom:
		return r.Custom
	default:
		return MemberAbilities
	}
}

// HasAbility returns true if the role has the ability passed.
func (r Role) HasAbility(a Ability) bool { return r.Abilities().Has(a) }

// roleJSON is the JSON representation of a Role.
type roleJSON struct {
	Level     string   `json:"level"`
	Abilities []string `json:"abilities,omitempty"`
}

// MarshalJSON implements json.Marshaler.
func (r Role) MarshalJSON() ([]byte, error) {
	rj := roleJSON{Level: r.Level.String()}
	if r.Level == LevelCustom {
		rj.Abilities = r.Custom.Names()
	}
	return json.Marshal(rj)
}

// UnmarshalJSON implements json.Unmarshaler.
func (r *Role) UnmarshalJSON(data []byte) error {
	var rj roleJSON
	if err := json.Unmarshal(data, &rj); err != nil {
		return err
	}
	l, ok := ParseLevel(rj.Level)
	if !ok {
		l = LevelMember
	}
	*r = NewRole(l)
	if l == LevelCustom && rj.Abilities != nil {
		var a Ability
		for _, name := range rj.Abilities {
			if parsed, ok := ParseAbility(name); ok {
				a |= parsed
			}
		}
		r.Custom = a
	}
	return nil
}

// Store holds the roles of players and persists them to a JSON file.
type Store struct {
	mu      sync.RWMutex
	path    string
	def     Role
	players map[string]Role
}

type storeJSON struct {
	Default string          `json:"default"`
	Players map[string]Role `json:"players"`
}

// Open loads a permission store from path. If the file does not exist, an
// empty store is returned and the file is created on the first save.
func Open(path string) (*Store, error) {
	s := &Store{
		path:    path,
		def:     NewRole(LevelMember),
		players: make(map[string]Role),
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var sj storeJSON
	if err := json.Unmarshal(data, &sj); err != nil {
		return s, err
	}
	if l, ok := ParseLevel(sj.Default); ok {
		s.def = NewRole(l)
	}
	for name, role := range sj.Players {
		s.players[strings.ToLower(name)] = role
	}
	return s, nil
}

// Path returns the file path the store is persisted to.
func (s *Store) Path() string { return s.path }

// Default returns the role assigned to players without an explicit entry.
func (s *Store) Default() Role {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.def
}

// Role returns the role of the player with the name passed.
func (s *Store) Role(name string) Role {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.roleLocked(name)
}

// RoleForJoin returns the role of a player that is joining. If the store is
// still completely empty, the first player to join is made an operator so
// that the server can be managed without editing the file by hand. Once any
// role has been configured, this bootstrap no longer applies.
func (s *Store) RoleForJoin(name string) (Role, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.players[strings.ToLower(name)]; ok {
		return r, false, nil
	}
	if s.def.HasAbility(AbilityOperatorCommands) || len(s.players) > 0 {
		return s.def, false, nil
	}
	r := NewRole(LevelOperator)
	s.players[strings.ToLower(name)] = r
	return r, true, s.saveLocked()
}

// Set assigns a role to the player with the name passed and saves the store.
func (s *Store) Set(name string, role Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.players[strings.ToLower(name)] = role
	return s.saveLocked()
}

// Snapshot returns a copy of all explicitly configured player roles.
func (s *Store) Snapshot() map[string]Role {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := make(map[string]Role, len(s.players))
	for name, role := range s.players {
		m[name] = role
	}
	return m
}

func (s *Store) roleLocked(name string) Role {
	if r, ok := s.players[strings.ToLower(name)]; ok {
		return r
	}
	return s.def
}

func (s *Store) saveLocked() error {
	sj := storeJSON{
		Default: s.def.Level.String(),
		Players: make(map[string]Role, len(s.players)),
	}
	names := make([]string, 0, len(s.players))
	for name := range s.players {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sj.Players[name] = s.players[name]
	}
	data, err := json.MarshalIndent(sj, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
