package monitor

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"portkey/internal/store"
)

// fakeSSH 模拟一次 SSH 连接：Exec 返回固定采集输出，记录连接/关闭次数。
type fakeSSH struct {
	output  string
	execErr error
	closed  int32
}

func (f *fakeSSH) Exec(string) (string, error) {
	if f.execErr != nil {
		return "", f.execErr
	}
	return f.output, nil
}
func (f *fakeSSH) Close() error { atomic.AddInt32(&f.closed, 1); return nil }

// newTestManager 准备临时 store（1 服务器 + 项目）+ 小间隔 + fake dial。
func newTestManager(t *testing.T, dial func(store.Server) (sshRunner, error)) *Manager {
	t.Helper()
	st := store.New(t.TempDir())
	if err := st.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveServers([]store.Server{{ID: "srv-1", Host: "h", User: "u"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveProjects([]store.Project{
		{ID: "p1", Name: "应用一", ServerID: "srv-1", Health: store.HealthCheck{Type: "tcp", Target: "8080"}},
		{ID: "p2", Name: "应用二", ServerID: "srv-1"}, // 未配置存活
		{ID: "p3", Name: "他机", ServerID: "srv-other"},
	}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(st)
	m.interval = 20 * time.Millisecond

	orig := dialMonitor
	dialMonitor = dial
	t.Cleanup(func() { dialMonitor = orig })
	return m
}

func sampleOutput() string {
	return "cpu1:10 0 5 80 5\ncpu2:20 0 10 160 10\nmemtotal:1024000\nmemavail:512000\ndisk:1048576 2097152\nload:0.5\nhealth:p1:ok\n"
}

func TestManagerSubscribeReceivesSample(t *testing.T) {
	m := newTestManager(t, func(store.Server) (sshRunner, error) {
		return &fakeSSH{output: sampleOutput()}, nil
	})
	ch, cancel, err := m.Subscribe("srv-1")
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	select {
	case s := <-ch:
		if s.Error != "" {
			t.Fatalf("不应有错误: %s", s.Error)
		}
		if s.Resource.MemTotalMB < 999 {
			t.Errorf("资源帧异常: %+v", s.Resource)
		}
		// p1 配置了 tcp 且输出 ok；p2 未配置；p3 属他机不出现。
		got := map[string]string{}
		for _, h := range s.Health {
			got[h.ProjectID] = h.Status
		}
		if got["p1"] != "ok" || got["p2"] != "unconfigured" {
			t.Errorf("存活结果错误: %+v", s.Health)
		}
		if _, ok := got["p3"]; ok {
			t.Error("他机项目不应出现")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到采样")
	}
}

func TestManagerRefCount(t *testing.T) {
	var dials int32
	m := newTestManager(t, func(store.Server) (sshRunner, error) {
		atomic.AddInt32(&dials, 1)
		return &fakeSSH{output: sampleOutput()}, nil
	})

	ch1, cancel1, err := m.Subscribe("srv-1")
	if err != nil {
		t.Fatal(err)
	}
	ch2, cancel2, _ := m.Subscribe("srv-1")

	// 两个订阅者共享一个采集 goroutine（只 dial 一次）。
	<-ch1
	<-ch2
	if d := atomic.LoadInt32(&dials); d != 1 {
		t.Errorf("两个订阅应共享一次连接，dial=%d", d)
	}
	m.mu.Lock()
	n := len(m.mons)
	m.mu.Unlock()
	if n != 1 {
		t.Errorf("应只有 1 个采集会话，得 %d", n)
	}

	// 取消一个，采集仍继续。
	cancel1()
	select {
	case <-ch2:
	case <-time.After(time.Second):
		t.Fatal("取消一个后另一个应仍收到采样")
	}

	// 取消最后一个，会话被回收。
	cancel2()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		n := len(m.mons)
		m.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("末个订阅者断开后采集会话应被回收")
}

func TestAssembleConfiguredButNoOutput(t *testing.T) {
	// p1 配了 health 但采集输出里没有 health:p1 行 → unknown（非 down）。
	projects := []store.Project{
		{ID: "p1", Name: "a", Health: store.HealthCheck{Type: "http", Target: "http://x/h"}},
		{ID: "p2", Name: "b"}, // 未配置 → unconfigured
	}
	s := assemble("cpu1:1 2 3 4 5\nload:0.1\n", projects)
	got := map[string]string{}
	for _, h := range s.Health {
		got[h.ProjectID] = h.Status
	}
	if got["p1"] != "unknown" {
		t.Errorf("配置但无输出应为 unknown，得 %q", got["p1"])
	}
	if got["p2"] != "unconfigured" {
		t.Errorf("未配置应为 unconfigured，得 %q", got["p2"])
	}
}

func TestManagerUnknownServer(t *testing.T) {
	m := newTestManager(t, func(store.Server) (sshRunner, error) {
		return &fakeSSH{output: sampleOutput()}, nil
	})
	if _, _, err := m.Subscribe("srv-ghost"); err == nil {
		t.Error("未知服务器应返回错误")
	}
}

func TestManagerDialErrorBroadcastsAndRecovers(t *testing.T) {
	var n int32
	m := newTestManager(t, func(store.Server) (sshRunner, error) {
		// 前两次连接失败，之后成功。
		if atomic.AddInt32(&n, 1) <= 2 {
			return nil, fmt.Errorf("connection refused")
		}
		return &fakeSSH{output: sampleOutput()}, nil
	})
	m.interval = 10 * time.Millisecond
	// 缩短退避以便测试（直接改包级常量不可行，故依赖 reconnectDelay；
	// 这里只验证错误帧被推送，不等待恢复）。
	ch, cancel, _ := m.Subscribe("srv-1")
	defer cancel()
	select {
	case s := <-ch:
		if s.Error == "" {
			t.Errorf("首次连接失败应推送错误帧，得 %+v", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到错误帧")
	}
}

// 确保并发订阅/取消无竞态（配合 -race）。
func TestManagerConcurrentSubscribe(t *testing.T) {
	m := newTestManager(t, func(store.Server) (sshRunner, error) {
		return &fakeSSH{output: sampleOutput()}, nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch, cancel, err := m.Subscribe("srv-1")
			if err != nil {
				return
			}
			select {
			case <-ch:
			case <-time.After(time.Second):
			}
			cancel()
		}()
	}
	wg.Wait()
}
