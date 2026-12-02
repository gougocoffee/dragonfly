package main

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// menuCooldown 是表单刚关闭后忽略右键的时长。客户端点 X 关掉 UI 之后，
// 常常还会把“点 X 的那一下”再当成一次右键发上来，不加冷却菜单就会自己弹回来。
const menuCooldown = 600 * time.Millisecond

// menuState 记录单个玩家的菜单状态。
type menuState struct {
	open     bool
	closedAt time.Time
}

// states 管理所有玩家的菜单状态。
type states struct {
	mu sync.Mutex
	m  map[uuid.UUID]*menuState
}

func (s *states) get(id uuid.UUID) *menuState {
	st, ok := s.m[id]
	if !ok {
		st = &menuState{}
		s.m[id] = st
	}
	return st
}

// open 标记菜单已打开。如果菜单已经开着，或者刚关掉还在冷却，就返回 false，
// 表示这次右键应当被吞掉，不再弹新表单。
func (s *states) open(id uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.get(id)
	if st.open {
		return false
	}
	if !st.closedAt.IsZero() && time.Since(st.closedAt) < menuCooldown {
		return false
	}
	st.open = true
	return true
}

// closed 标记菜单已关闭（点按钮、点 X、或者被主动关掉都算）。
func (s *states) closed(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.get(id)
	st.open = false
	st.closedAt = time.Now()
}

// navigate 表示表单是在内部换页（进分类 / 返回顶层），不算玩家关掉了菜单，
// 所以这里保持“开着”的状态并清掉冷却，让下一层表单能直接弹出来。
func (s *states) navigate(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.get(id)
	st.open = true
	st.closedAt = time.Time{}
}

// busy 判断玩家现在该不该忽略右键：表单开着，或者刚刚关掉。
func (s *states) busy(id uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.m[id]
	if !ok {
		return false
	}
	return st.open || time.Since(st.closedAt) < menuCooldown
}

// forget 在玩家退出时清掉状态。
func (s *states) forget(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
}
