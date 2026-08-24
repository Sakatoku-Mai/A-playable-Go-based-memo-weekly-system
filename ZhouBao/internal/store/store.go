package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Note 表示一条便签
type Note struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
	DoneAt    time.Time `json:"done_at,omitempty"`
}

// Store 负责便签数据的持久化
type Store struct {
	mu       sync.RWMutex
	path     string
	notes    []Note
}

// New 创建或加载一个 Store，dataDir 为数据目录
func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	s := &Store{
		path:  filepath.Join(dataDir, "notes.json"),
		notes: []Note{},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // 首次运行，空数据
		}
		return fmt.Errorf("读取数据文件失败: %w", err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, &s.notes); err != nil {
		return fmt.Errorf("解析数据文件失败: %w", err)
	}
	return nil
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.notes, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化数据失败: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return fmt.Errorf("写入数据文件失败: %w", err)
	}
	return nil
}

// Add 新增一条便签
func (s *Store) Add(content string) (Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := Note{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		Content:   content,
		Done:      false,
		CreatedAt: time.Now(),
	}
	s.notes = append(s.notes, n)
	return n, s.save()
}

// Toggle 切换便签完成状态
func (s *Store) Toggle(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.notes {
		if s.notes[i].ID == id {
			s.notes[i].Done = !s.notes[i].Done
			if s.notes[i].Done {
				s.notes[i].DoneAt = time.Now()
			} else {
				s.notes[i].DoneAt = time.Time{}
			}
			break
		}
	}
	return s.save()
}

// Remove 删除一条便签
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.notes {
		if s.notes[i].ID == id {
			s.notes = append(s.notes[:i], s.notes[i+1:]...)
			break
		}
	}
	return s.save()
}

// ClearDone 删除所有已完成事项，仅保留未完成事项
func (s *Store) ClearDone() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.notes[:0]
	for _, n := range s.notes {
		if !n.Done {
			kept = append(kept, n)
		}
	}
	s.notes = kept
	return s.save()
}

// List 返回所有便签（按创建时间倒序）
func (s *Store) List() []Note {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Note, len(s.notes))
	copy(out, s.notes)
	// 倒序：最新的在最上面
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// DoneNotes 返回已完成的便签
func (s *Store) DoneNotes() []Note {
	all := s.List()
	var out []Note
	for _, n := range all {
		if n.Done {
			out = append(out, n)
		}
	}
	return out
}

// UndoneNotes 返回未完成的便签
func (s *Store) UndoneNotes() []Note {
	all := s.List()
	var out []Note
	for _, n := range all {
		if !n.Done {
			out = append(out, n)
		}
	}
	return out
}
