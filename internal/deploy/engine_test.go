package deploy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"portkey/internal/hub"
	"portkey/internal/store"
)

// fakeRunner 模拟 SSH：按命令子串决定失败/阻塞。
type fakeRunner struct {
	failOn  string    // 命令含该子串 → 返回错误
	blockOn string    // 命令含该子串 → 阻塞直到 ctx 取消
	cmds    *[]string // 记录执行过的命令
}

func (f *fakeRunner) Run(ctx context.Context, cwd, cmd string, onLine func(string)) error {
	*f.cmds = append(*f.cmds, cmd)
	if f.blockOn != "" && strings.Contains(cmd, f.blockOn) {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.failOn != "" && strings.Contains(cmd, f.failOn) {
		return errors.New("模拟步骤失败")
	}
	if strings.Contains(cmd, "git log -1") || strings.Contains(cmd, "log -1 --format") {
		onLine("abc1234567")
		onLine("fix: 测试提交")
		return nil
	}
	onLine("fake output: " + cmd)
	return nil
}
func (f *fakeRunner) Close() error { return nil }

// newTestEngine 准备临时数据目录 + 一个项目（默认 skip_git_sync）+ 一台服务器，
// 并把 dialFn 换成 fake。返回引擎、项目 ID 和命令记录。
func newTestEngine(t *testing.T, fake *fakeRunner, mutate func(*store.Project)) (*Engine, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	st := store.New(dir)
	if err := st.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	proj := store.Project{
		ID: "proj-test", Name: "t", RepoID: "repo-test", ServerID: "srv-test",
		Branch: "main", Path: "/srv/app", SkipGitSync: true,
		Steps: []store.Step{{Name: "构建", Command: "make build"}, {Name: "重启", Command: "make restart"}},
	}
	if mutate != nil {
		mutate(&proj)
	}
	if err := st.SaveProjects([]store.Project{proj}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveServers([]store.Server{{ID: "srv-test", Host: "h", User: "u"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRepos([]store.Repo{{ID: "repo-test", Platform: "github", URL: "https://github.com/u/r.git", Branch: "main"}}); err != nil {
		t.Fatal(err)
	}

	cmds := []string{}
	fake.cmds = &cmds
	orig := dialFn
	dialFn = func(s store.Server) (runner, error) { return fake, nil }
	t.Cleanup(func() { dialFn = orig })

	return NewEngine(st, hub.New(), 5, 0, 0), proj.ID, &cmds
}

// waitIdle 轮询直到部署结束（state 回到 idle），超时报错。
func waitIdle(t *testing.T, e *Engine, pid string) DeployStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := e.Status(pid)
		if st.State == DeployIdle && len(st.Steps) > 0 {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("部署未在期限内结束: %+v", e.Status(pid))
	return DeployStatus{}
}

func TestDeploySuccess(t *testing.T) {
	e, pid, _ := newTestEngine(t, &fakeRunner{}, nil)
	if err := e.Trigger(pid, "manual"); err != nil {
		t.Fatal(err)
	}
	st := waitIdle(t, e, pid)
	for _, s := range st.Steps {
		if s.Status != StateSuccess {
			t.Errorf("步骤 %s 状态 %s，期望 success", s.Name, s.Status)
		}
	}
	recs, err := e.History(pid)
	if err != nil || len(recs) != 1 {
		t.Fatalf("history: %v %v", recs, err)
	}
	if recs[0].Status != StateSuccess {
		t.Errorf("记录状态 %s，期望 success", recs[0].Status)
	}
}

func TestDeployFailSkipsRest(t *testing.T) {
	e, pid, _ := newTestEngine(t, &fakeRunner{failOn: "make build"}, nil)
	_ = e.Trigger(pid, "manual")
	st := waitIdle(t, e, pid)
	if st.Steps[0].Status != StateFailed {
		t.Errorf("步骤1 状态 %s，期望 failed", st.Steps[0].Status)
	}
	if st.Steps[1].Status != StateSkipped {
		t.Errorf("步骤2 状态 %s，期望 skipped", st.Steps[1].Status)
	}
	recs, _ := e.History(pid)
	if recs[0].Status != StateFailed {
		t.Errorf("记录状态 %s，期望 failed", recs[0].Status)
	}
}

func TestDeployWithGitSync(t *testing.T) {
	e, pid, cmds := newTestEngine(t, &fakeRunner{}, func(p *store.Project) {
		p.SkipGitSync = false
		p.Branch = "develop"
	})
	_ = e.Trigger(pid, "manual")
	st := waitIdle(t, e, pid)

	if len(st.Steps) != 3 || st.Steps[0].Name != "代码同步" {
		t.Fatalf("应有内建同步步骤在首位: %+v", st.Steps)
	}
	for _, s := range st.Steps {
		if s.Status != StateSuccess {
			t.Errorf("步骤 %s = %s", s.Name, s.Status)
		}
	}
	// 第一条命令是同步命令，且用项目分支 develop。
	first := (*cmds)[0]
	if !strings.Contains(first, "checkout -B develop FETCH_HEAD") {
		t.Errorf("同步命令未使用项目分支: %s", first)
	}
	// 成功后采集了 commit 信息。
	recs, _ := e.History(pid)
	if recs[0].Commit != "abc1234567" || recs[0].CommitMsg != "fix: 测试提交" {
		t.Errorf("commit 信息未记录: %+v", recs[0])
	}
}

func TestRollbackStaysOnBranch(t *testing.T) {
	e, pid, cmds := newTestEngine(t, &fakeRunner{}, func(p *store.Project) {
		p.SkipGitSync = false
	})
	_ = e.Rollback(pid, "deadbeef")
	waitIdle(t, e, pid)
	first := (*cmds)[0]
	if !strings.Contains(first, "checkout -B main deadbeef") {
		t.Errorf("回滚应 checkout -B 回到分支: %s", first)
	}
}

func TestMissingProjectFailsCleanly(t *testing.T) {
	e, _, _ := newTestEngine(t, &fakeRunner{}, nil)
	_ = e.Trigger("proj-ghost", "manual")
	deadline := time.Now().Add(2 * time.Second)
	var recs []Record
	for time.Now().Before(deadline) {
		recs, _ = e.History("proj-ghost")
		if len(recs) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(recs) != 1 || recs[0].Status != StateFailed {
		t.Fatalf("应落一条 failed 历史: %+v", recs)
	}
	if st := e.Status("proj-ghost"); st.State != DeployIdle {
		t.Errorf("缺失项目应回到 idle，得到 %s", st.State)
	}
}

func TestStatusDoesNotCreateRuntime(t *testing.T) {
	e, _, _ := newTestEngine(t, &fakeRunner{}, nil)
	_ = e.Status("proj-nonexistent")
	e.mu.Lock()
	_, exists := e.runtimes["proj-nonexistent"]
	e.mu.Unlock()
	if exists {
		t.Error("Status 查询不应创建 runtime")
	}
}

func TestQueueFull(t *testing.T) {
	e, pid, _ := newTestEngine(t, &fakeRunner{blockOn: "make build"}, nil)
	_ = e.Trigger(pid, "manual") // 占住运行
	waitState(t, e, pid, DeployRunning)
	_ = e.Trigger(pid, "manual") // 占住队列
	if err := e.Trigger(pid, "manual"); err != ErrQueueFull {
		t.Errorf("第三次触发应返回 ErrQueueFull，得到 %v", err)
	}
	// 排干两个部署再结束：否则队列中的部署会在 TempDir 清理后继续写文件。
	_ = e.Cancel(pid)                   // 取消正在运行的
	waitState(t, e, pid, DeployRunning) // 等队列中的开始运行
	_ = e.Cancel(pid)                   // 再取消它
	waitIdle(t, e, pid)
}

// waitState 轮询直到部署进入指定状态。
func waitState(t *testing.T, e *Engine, pid, state string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if e.Status(pid).State == state {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("未在期限内进入 %s 态: %+v", state, e.Status(pid))
}

func TestCancelDeploy(t *testing.T) {
	e, pid, _ := newTestEngine(t, &fakeRunner{blockOn: "make build"}, nil)
	_ = e.Trigger(pid, "manual")
	// 等待进入运行态。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && e.Status(pid).State != DeployRunning {
		time.Sleep(10 * time.Millisecond)
	}
	if err := e.Cancel(pid); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	st := waitIdle(t, e, pid)
	if st.Steps[0].Status != StateFailed {
		t.Errorf("被取消步骤应为 failed: %+v", st.Steps)
	}
	if st.Steps[1].Status != StateSkipped {
		t.Errorf("后续步骤应为 skipped: %+v", st.Steps)
	}
	recs, _ := e.History(pid)
	if recs[0].Status != StateCanceled {
		t.Errorf("历史状态应为 canceled，得到 %s", recs[0].Status)
	}
}

func TestCancelWhenIdle(t *testing.T) {
	e, pid, _ := newTestEngine(t, &fakeRunner{}, nil)
	if err := e.Cancel(pid); err != ErrNotRunning {
		t.Errorf("空闲时取消应返回 ErrNotRunning，得到 %v", err)
	}
}
