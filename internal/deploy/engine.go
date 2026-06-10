// Package deploy 实现部署引擎：每项目独立队列（容量 1）、步骤顺序执行、
// 状态机、超时控制、实时日志（推送 hub + 写日志文件）以及回滚。
package deploy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"portkey/internal/hub"
	"portkey/internal/sshx"
	"portkey/internal/store"
)

// 步骤状态。
const (
	StatePending = "pending"
	StateRunning = "running"
	StateSuccess = "success"
	StateFailed  = "failed"
	StateSkipped = "skipped"
)

// 部署整体状态。
const (
	DeployIdle    = "idle"
	DeployWaiting = "waiting"
	DeployRunning = "running"
)

// ErrQueueFull 表示该项目已有部署在运行且队列已满。
var ErrQueueFull = fmt.Errorf("部署队列已满，请稍后再试")

// runner 抽象一次部署所需的 SSH 能力，便于测试注入 fake。
type runner interface {
	Run(ctx context.Context, cwd, command string, onLine func(string)) error
	Exec(command string) (string, error)
	Close() error
}

// dialFn 建立 SSH 连接；测试中替换为 fake。
var dialFn = func(s store.Server) (runner, error) { return sshx.Dial(s) }

// StepStatus 是单个步骤的运行态。
type StepStatus struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Duration float64 `json:"duration"`
}

// DeployStatus 是某项目当前（或最近一次）部署的运行态，存于内存。
type DeployStatus struct {
	ProjectID string       `json:"project_id"`
	State     string       `json:"state"`
	Trigger   string       `json:"trigger"`
	StartedAt time.Time    `json:"started_at"`
	LogFile   string       `json:"log_file"`
	Steps     []StepStatus `json:"steps"`
}

type triggerReq struct {
	trigger      string
	rollbackHash string // 非空表示回滚
}

type runtime struct {
	queue  chan triggerReq
	mu     sync.RWMutex
	status *DeployStatus
}

// Engine 管理所有项目的部署。
type Engine struct {
	store          *store.Store
	hub            *hub.Hub
	defaultTimeout int
	keepDays       int
	keepCount      int

	mu       sync.Mutex
	runtimes map[string]*runtime
}

func NewEngine(s *store.Store, h *hub.Hub, defaultTimeout, keepDays, keepCount int) *Engine {
	return &Engine{
		store:          s,
		hub:            h,
		defaultTimeout: defaultTimeout,
		keepDays:       keepDays,
		keepCount:      keepCount,
		runtimes:       map[string]*runtime{},
	}
}

// Hub 暴露日志广播器，供 WebSocket handler 订阅。
func (e *Engine) Hub() *hub.Hub { return e.hub }

func (e *Engine) runtimeFor(pid string) *runtime {
	e.mu.Lock()
	defer e.mu.Unlock()
	rt := e.runtimes[pid]
	if rt == nil {
		rt = &runtime{
			queue:  make(chan triggerReq, 1),
			status: &DeployStatus{ProjectID: pid, State: DeployIdle},
		}
		e.runtimes[pid] = rt
		go e.worker(pid, rt)
	}
	return rt
}

// worker 是每项目唯一的串行执行者：队列里同时只允许一个等待项。
func (e *Engine) worker(pid string, rt *runtime) {
	for req := range rt.queue {
		e.runDeploy(pid, rt, req)
	}
}

// Trigger 触发一次部署。非阻塞：队列满则返回 ErrQueueFull。
func (e *Engine) Trigger(pid, trigger string) error {
	return e.enqueue(pid, triggerReq{trigger: trigger})
}

// Rollback 触发回滚：checkout 到指定 commit 后重跑步骤。
func (e *Engine) Rollback(pid, hash string) error {
	return e.enqueue(pid, triggerReq{trigger: "rollback", rollbackHash: hash})
}

func (e *Engine) enqueue(pid string, req triggerReq) error {
	rt := e.runtimeFor(pid)
	select {
	case rt.queue <- req:
		rt.mu.Lock()
		if rt.status.State == DeployRunning {
			rt.status.State = DeployWaiting
		}
		rt.mu.Unlock()
		return nil
	default:
		return ErrQueueFull
	}
}

// Status 返回项目当前/最近一次部署状态。
func (e *Engine) Status(pid string) DeployStatus {
	rt := e.runtimeFor(pid)
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	cp := *rt.status
	cp.Steps = append([]StepStatus(nil), rt.status.Steps...)
	return cp
}

// runDeploy 执行一次完整部署。
func (e *Engine) runDeploy(pid string, rt *runtime, req triggerReq) {
	proj, err := e.store.Project(pid)
	if err != nil {
		return
	}
	server, err := e.store.Server(proj.ServerID)
	if err != nil {
		e.hub.Publish(pid, "✗ 找不到目标服务器配置")
		return
	}

	ts := time.Now().Format("20060102_150405")
	logPath := filepath.Join(e.projectLogDir(pid), ts+".log")
	_ = os.MkdirAll(e.projectLogDir(pid), 0o755)
	logFile, _ := os.Create(logPath)

	// 初始化状态：所有步骤 pending。
	steps := make([]StepStatus, len(proj.Steps))
	for i, s := range proj.Steps {
		steps[i] = StepStatus{Name: s.Name, Status: StatePending}
	}
	rt.mu.Lock()
	rt.status = &DeployStatus{
		ProjectID: pid, State: DeployRunning, Trigger: req.trigger,
		StartedAt: time.Now(), LogFile: ts + ".log", Steps: steps,
	}
	rt.mu.Unlock()

	emit := func(line string) {
		e.hub.Publish(pid, line)
		if logFile != nil {
			fmt.Fprintln(logFile, line)
		}
	}
	setStep := func(i int, status string, dur float64) {
		rt.mu.Lock()
		rt.status.Steps[i].Status = status
		rt.status.Steps[i].Duration = dur
		rt.mu.Unlock()
	}

	emit(fmt.Sprintf("==== 部署开始 [%s] 触发=%s ====", ts, req.trigger))

	client, err := dialFn(*server)
	if err != nil {
		emit("✗ " + err.Error())
		e.finish(pid, rt, logFile, Record{Time: ts, Trigger: req.trigger, Status: StateFailed, LogFile: ts + ".log"})
		return
	}
	defer client.Close()

	timeout := proj.Timeout
	if timeout <= 0 {
		timeout = e.defaultTimeout
	}

	// 回滚：先 checkout 到目标 commit。
	if req.rollbackHash != "" {
		emit("→ 回滚到 commit " + req.rollbackHash)
		if _, err := client.Exec(fmt.Sprintf("git -C %s checkout %s", proj.Path, req.rollbackHash)); err != nil {
			emit("✗ 回滚 checkout 失败: " + err.Error())
			e.finish(pid, rt, logFile, Record{Time: ts, Trigger: req.trigger, Status: StateFailed, LogFile: ts + ".log"})
			return
		}
	}

	envPrefix := buildEnvPrefix(proj.Env)
	failed := false

	for i, step := range proj.Steps {
		if failed {
			setStep(i, StateSkipped, 0)
			emit(fmt.Sprintf("⤼ [%d/%d] %s — 跳过", i+1, len(proj.Steps), step.Name))
			continue
		}
		setStep(i, StateRunning, 0)
		emit(fmt.Sprintf("→ [%d/%d] %s", i+1, len(proj.Steps), step.Name))

		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
		start := time.Now()
		cmd := envPrefix + step.Command
		runErr := client.Run(ctx, proj.Path, cmd, emit)
		cancel()
		dur := time.Since(start).Seconds()

		if runErr != nil {
			if ctx.Err() == context.DeadlineExceeded {
				emit(fmt.Sprintf("✗ 步骤超时（>%ds）", timeout))
			} else {
				emit("✗ " + runErr.Error())
			}
			setStep(i, StateFailed, dur)
			failed = true
			continue
		}
		setStep(i, StateSuccess, dur)
		emit(fmt.Sprintf("✓ %s (%.1fs)", step.Name, dur))
	}

	rec := Record{Time: ts, Trigger: req.trigger, LogFile: ts + ".log"}
	if failed {
		rec.Status = StateFailed
		emit("==== 部署失败 ====")
	} else {
		rec.Status = StateSuccess
		// 记录当前 commit hash，供回滚使用。
		if out, err := client.Exec(fmt.Sprintf("git -C %s rev-parse HEAD", proj.Path)); err == nil {
			rec.Commit = strings.TrimSpace(out)
		}
		emit("==== 部署成功 ====")
	}
	e.finish(pid, rt, logFile, rec)
}

func (e *Engine) finish(pid string, rt *runtime, logFile *os.File, rec Record) {
	if rt.status.StartedAt.IsZero() {
		rec.Duration = 0
	} else {
		rec.Duration = time.Since(rt.status.StartedAt).Seconds()
	}
	if logFile != nil {
		logFile.Close()
	}
	_ = e.appendRecord(pid, rec)
	rt.mu.Lock()
	rt.status.State = DeployIdle
	rt.mu.Unlock()
	e.cleanup(pid)
}

// buildEnvPrefix 把项目环境变量转成 `export K=V; ...` 前缀。
func buildEnvPrefix(env []store.EnvVar) string {
	if len(env) == 0 {
		return ""
	}
	var b strings.Builder
	for _, kv := range env {
		fmt.Fprintf(&b, "export %s=%q; ", kv.Key, kv.Value)
	}
	return b.String()
}
