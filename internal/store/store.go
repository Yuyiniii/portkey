// Package store 实现基于 TOML 文件的存储层。
//
// 核心约定：实体配置（servers/repos/projects/templates）在每次读取时
// 都从磁盘实时载入，因此手动编辑 TOML 文件后立即生效，无需重启。
// 写操作通过临时文件 + 原子 rename 落盘，并以文件级互斥锁串行化。
package store

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/BurntSushi/toml"
)

// Store 持有数据目录路径，并按文件粒度提供读写。
type Store struct {
	dataDir string

	// 每个文件一把写锁，序列化并发写，避免半写状态。
	muServers   sync.Mutex
	muRepos     sync.Mutex
	muProjects  sync.Mutex
	muTemplates sync.Mutex
}

// New 返回绑定到 dataDir 的 Store。
func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

func (s *Store) path(name string) string { return filepath.Join(s.dataDir, name) }

// KeysDir 返回 SSH 私钥目录。
func (s *Store) KeysDir() string { return filepath.Join(s.dataDir, "keys") }

// LogsDir 返回部署日志根目录。
func (s *Store) LogsDir() string { return filepath.Join(s.dataDir, "logs") }

// EnsureLayout 在 init 时创建数据目录骨架。
func (s *Store) EnsureLayout() error {
	for _, d := range []string{s.dataDir, s.KeysDir(), s.LogsDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// loadTOML 把文件解码到 out；文件不存在视为空集合（非错误）。
func loadTOML(path string, out interface{}) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return toml.Unmarshal(data, out)
}

// saveTOML 原子写入：先写临时文件再 rename。
func saveTOML(path string, v interface{}) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(v); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---- Servers ----

func (s *Store) Servers() ([]Server, error) {
	var f serverFile
	if err := loadTOML(s.path("servers.toml"), &f); err != nil {
		return nil, err
	}
	return f.Servers, nil
}

func (s *Store) Server(id string) (*Server, error) {
	list, err := s.Servers()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) SaveServers(list []Server) error {
	s.muServers.Lock()
	defer s.muServers.Unlock()
	return saveTOML(s.path("servers.toml"), serverFile{Servers: list})
}

// ---- Repos ----

func (s *Store) Repos() ([]Repo, error) {
	var f repoFile
	if err := loadTOML(s.path("repos.toml"), &f); err != nil {
		return nil, err
	}
	return f.Repos, nil
}

func (s *Store) Repo(id string) (*Repo, error) {
	list, err := s.Repos()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) SaveRepos(list []Repo) error {
	s.muRepos.Lock()
	defer s.muRepos.Unlock()
	return saveTOML(s.path("repos.toml"), repoFile{Repos: list})
}

// ---- Projects ----

func (s *Store) Projects() ([]Project, error) {
	var f projectFile
	if err := loadTOML(s.path("projects.toml"), &f); err != nil {
		return nil, err
	}
	return f.Projects, nil
}

func (s *Store) Project(id string) (*Project, error) {
	list, err := s.Projects()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) SaveProjects(list []Project) error {
	s.muProjects.Lock()
	defer s.muProjects.Unlock()
	return saveTOML(s.path("projects.toml"), projectFile{Projects: list})
}

// ---- Templates ----

func (s *Store) Templates() ([]Template, error) {
	var f templateFile
	if err := loadTOML(s.path("templates.toml"), &f); err != nil {
		return nil, err
	}
	return f.Templates, nil
}

func (s *Store) Template(id string) (*Template, error) {
	list, err := s.Templates()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) SaveTemplates(list []Template) error {
	s.muTemplates.Lock()
	defer s.muTemplates.Unlock()
	return saveTOML(s.path("templates.toml"), templateFile{Templates: list})
}

// EnsureBuiltinTemplates 保证内置模板齐全：templates.toml 为空时整体写入；
// 已有数据时按 ID 补齐缺失的内置模板（升级后新增的内置模板才能出现在
// 老安装里），用户自定义模板与已存在的条目一律不动。
func (s *Store) EnsureBuiltinTemplates() error {
	list, err := s.Templates()
	if err != nil {
		return err
	}
	exist := map[string]bool{}
	for _, t := range list {
		exist[t.ID] = true
	}
	changed := false
	for _, b := range BuiltinTemplates() {
		if !exist[b.ID] {
			list = append(list, b)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.SaveTemplates(list)
}

// ErrNotFound 表示按 ID 未找到实体。
var ErrNotFound = fmt.Errorf("not found")
