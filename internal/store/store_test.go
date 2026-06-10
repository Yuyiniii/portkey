// internal/store/store_test.go
package store

import "testing"

func TestServersRoundTrip(t *testing.T) {
	s := New(t.TempDir())
	if err := s.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	in := []Server{{ID: "srv-1", Name: "测试机", Host: "1.2.3.4", Port: 22, User: "root", EnvSource: "~/.bashrc"}}
	if err := s.SaveServers(in); err != nil {
		t.Fatal(err)
	}
	got, err := s.Server("srv-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "测试机" || got.EnvSource != "~/.bashrc" {
		t.Errorf("往返不一致: %+v", got)
	}
	if _, err := s.Server("srv-none"); err != ErrNotFound {
		t.Errorf("未知 ID 应返回 ErrNotFound，得到 %v", err)
	}
}

func TestProjectsRoundTrip(t *testing.T) {
	s := New(t.TempDir())
	_ = s.EnsureLayout()
	in := []Project{{
		ID: "proj-1", Name: "p", Branch: "develop", SkipGitSync: true,
		Steps: []Step{{Name: "构建", Command: "make"}},
		Env:   []EnvVar{{Key: "K", Value: "V"}},
	}}
	if err := s.SaveProjects(in); err != nil {
		t.Fatal(err)
	}
	got, err := s.Project("proj-1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.SkipGitSync || len(got.Steps) != 1 || got.Env[0].Key != "K" {
		t.Errorf("往返不一致: %+v", got)
	}
}

func TestSeedTemplatesIfEmpty(t *testing.T) {
	s := New(t.TempDir())
	_ = s.EnsureLayout()
	if err := s.SeedTemplatesIfEmpty(); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Templates()
	if len(list) == 0 {
		t.Fatal("应写入内置模板")
	}
	// 再次调用不应重复写。
	n := len(list)
	_ = s.SeedTemplatesIfEmpty()
	list2, _ := s.Templates()
	if len(list2) != n {
		t.Errorf("重复 seed: %d → %d", n, len(list2))
	}
}
