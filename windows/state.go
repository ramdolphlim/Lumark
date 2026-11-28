package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Persisted app state (the equivalent of UserDefaults on macOS): %APPDATA%\Lumark\state.json
type persisted struct {
	Settings  *string        `json:"settings,omitempty"`
	Session   *string        `json:"session,omitempty"`
	Placement map[string]int `json:"placement,omitempty"`
}

type store struct {
	mu   sync.Mutex
	path string
	data persisted
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "Lumark")
}

func openStore() *store {
	s := &store{path: filepath.Join(configDir(), "state.json")}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	return s
}

func (s *store) update(fn func(*persisted)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.data)
	b, _ := json.MarshalIndent(s.data, "", "  ")
	_ = os.MkdirAll(filepath.Dir(s.path), 0o755)
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, s.path)
	}
}

func (s *store) get() persisted {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}
