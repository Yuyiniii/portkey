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

func TestEnsureBuiltinTemplates(t *testing.T) {
	s := New(t.TempDir())
	_ = s.EnsureLayout()
	if err := s.EnsureBuiltinTemplates(); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Templates()
	if len(list) == 0 {
		t.Fatal("应写入内置模板")
	}
	// 再次调用不应重复写（幂等）。
	n := len(list)
	_ = s.EnsureBuiltinTemplates()
	list2, _ := s.Templates()
	if len(list2) != n {
		t.Errorf("重复写入: %d → %d", n, len(list2))
	}
	// 老安装升级场景：缺失的内置模板被补回，用户自定义模板不受影响。
	custom := Template{ID: "tpl-user-1", Name: "自定义"}
	trimmed := append(append([]Template{}, list2[1:]...), custom) // 删掉第一个内置 + 加一个自定义
	if err := s.SaveTemplates(trimmed); err != nil {
		t.Fatal(err)
	}
	_ = s.EnsureBuiltinTemplates()
	list3, _ := s.Templates()
	if len(list3) != n+1 {
		t.Fatalf("应补回缺失内置并保留自定义: %d != %d", len(list3), n+1)
	}
	found := map[string]bool{}
	for _, tpl := range list3 {
		found[tpl.ID] = true
	}
	if !found[list2[0].ID] || !found["tpl-user-1"] {
		t.Errorf("缺失内置 %s 应补回且自定义保留: %+v", list2[0].ID, found)
	}
	// 本期新增的两个 Docker 部署模板必须存在。
	if !found["tpl-docker-springcloud"] || !found["tpl-docker-compose"] {
		t.Error("应包含 tpl-docker-springcloud 与 tpl-docker-compose")
	}
}
