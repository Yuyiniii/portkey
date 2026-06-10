package monitor

import (
	"strings"
	"sync"
	"time"

	"portkey/internal/sshx"
	"portkey/internal/store"
)

// sshRunner 抽象监控所需的 SSH 能力，便于测试注入 fake。
type sshRunner interface {
	Exec(command string) (string, error)
	Close() error
}

// dialMonitor 建立 SSH 连接；测试中替换为 fake。
var dialMonitor = func(s store.Server) (sshRunner, error) { return sshx.Dial(s) }

const (
	defaultInterval = 3 * time.Second // 采样间隔
	reconnectDelay  = 5 * time.Second // SSH 失败后退避
)

// serverMon 是单台服务器的采集会话：一组订阅者共享一个采集 goroutine。
type serverMon struct {
	subs map[chan Sample]struct{}
	stop chan struct{}
}

// Manager 按服务器管理按需采集：首个订阅者启动 goroutine，末个断开即停止。
// 与部署引擎同构——零持久化，数据只经订阅通道推送。
type Manager struct {
	store    *store.Store
	interval time.Duration

	mu   sync.Mutex
	mons map[string]*serverMon
}

func NewManager(st *store.Store) *Manager {
	return &Manager{store: st, interval: defaultInterval, mons: map[string]*serverMon{}}
}

// Subscribe 订阅某服务器的监控采样。首个订阅者触发采集 goroutine 启动。
// 返回采样通道与取消函数；服务器不存在时返回错误。
func (m *Manager) Subscribe(serverID string) (<-chan Sample, func(), error) {
	if _, err := m.store.Server(serverID); err != nil {
		return nil, nil, err
	}
	ch := make(chan Sample, 4)
	m.mu.Lock()
	sm := m.mons[serverID]
	if sm == nil {
		sm = &serverMon{subs: map[chan Sample]struct{}{}, stop: make(chan struct{})}
		m.mons[serverID] = sm
		go m.loop(serverID, sm)
	}
	sm.subs[ch] = struct{}{}
	m.mu.Unlock()

	cancel := func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if _, ok := sm.subs[ch]; ok {
			delete(sm.subs, ch)
			close(ch)
		}
		if len(sm.subs) == 0 && m.mons[serverID] == sm {
			close(sm.stop)
			delete(m.mons, serverID)
		}
	}
	return ch, cancel, nil
}

// loop 是单台服务器的采集循环：连接 → 采集 → 广播 → 等待间隔，直至停止。
// SSH 失败时广播错误帧并退避重连。
func (m *Manager) loop(serverID string, sm *serverMon) {
	var client sshRunner
	defer func() {
		if client != nil {
			client.Close()
		}
	}()

	for {
		if client == nil {
			srv, err := m.store.Server(serverID)
			if err != nil {
				m.broadcast(sm, Sample{Error: "服务器配置不存在"})
				if m.wait(sm, reconnectDelay) {
					return
				}
				continue
			}
			c, err := dialMonitor(*srv)
			if err != nil {
				m.broadcast(sm, Sample{Error: "SSH 连接失败: " + err.Error()})
				if m.wait(sm, reconnectDelay) {
					return
				}
				continue
			}
			client = c
		}

		projects := m.projectsForServer(serverID)
		out, err := client.Exec(BuildCollectScript(projects))
		if err != nil {
			client.Close()
			client = nil
			m.broadcast(sm, Sample{Error: "采集失败: " + err.Error()})
			if m.wait(sm, reconnectDelay) {
				return
			}
			continue
		}
		m.broadcast(sm, assemble(out, projects))

		if m.wait(sm, m.interval) {
			return
		}
	}
}

// wait 等待 d 或停止信号；返回 true 表示应退出循环。
func (m *Manager) wait(sm *serverMon, d time.Duration) bool {
	select {
	case <-sm.stop:
		return true
	case <-time.After(d):
		return false
	}
}

// broadcast 向该服务器的所有订阅者非阻塞推送；来不及消费则丢弃（不阻塞采集）。
func (m *Manager) broadcast(sm *serverMon, s Sample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch := range sm.subs {
		select {
		case ch <- s:
		default:
		}
	}
}

// projectsForServer 实时读取归属该服务器的项目（保持配置即时生效）。
func (m *Manager) projectsForServer(serverID string) []store.Project {
	all, err := m.store.Projects()
	if err != nil {
		return nil
	}
	var out []store.Project
	for _, p := range all {
		if p.ServerID == serverID {
			out = append(out, p)
		}
	}
	return out
}

// assemble 把采集输出组装为推送样本：资源帧 + 各项目存活（未配置记 unconfigured）。
func assemble(raw string, projects []store.Project) Sample {
	hmap := ParseHealth(raw)
	health := make([]HealthResult, 0, len(projects))
	for _, p := range projects {
		status := "unconfigured"
		if p.Health.Type != "" && strings.TrimSpace(p.Health.Target) != "" {
			if s, ok := hmap[p.ID]; ok {
				status = s // ok 或 down（命令实际执行的结论）
			} else {
				// 配置了但输出里没有该项目的结果行（如探测工具缺失、输出被污染）：
				// 记为 unknown 而非 down，避免把「探测失败」误报成「应用宕机」。
				status = "unknown"
			}
		}
		health = append(health, HealthResult{ProjectID: p.ID, Name: p.Name, Status: status})
	}
	return Sample{Resource: ParseFrame(raw), Health: health}
}
