// Package deploy 实现部署引擎：每项目独立队列（容量 1）、步骤顺序执行、
// 状态机、超时控制、实时日志（推送 hub + 写日志文件）以及回滚。
package deploy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"portkey/internal/hub"
	"portkey/internal/sshx"
	"portkey/internal/store"
)

// 步骤状态。
const (
	StatePending  = "pending"
	StateRunning  = "running"
	StateSuccess  = "success"
	StateFailed   = "failed"
	StateSkipped  = "skipped"
	StateCanceled = "canceled"
)

// 部署整体状态。
const (
	DeployIdle    = "idle"
	DeployWaiting = "waiting"
	DeployRunning = "running"
)

// ErrQueueFull 表示该项目已有部署在运行且队列已满。
var ErrQueueFull = fmt.Errorf("部署队列已满，请稍后再试")

// ErrNotRunning 表示当前没有正在运行的部署可取消。
var ErrNotRunning = fmt.Errorf("当前没有正在运行的部署")

// runner 抽象一次部署所需的 SSH 能力，便于测试注入 fake。
type runner interface {
	Run(ctx context.Context, cwd, command string, onLine func(string)) error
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
	queue    chan triggerReq
	mu       sync.RWMutex
	status   *DeployStatus
	cancel   context.CancelFunc // 当前运行中步骤的取消函数（仅运行时非 nil）
	canceled bool               // 本次部署是否被手动取消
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

// Cancel 取消正在运行的部署：关闭当前步骤的 SSH 会话，后续步骤跳过，
// 历史记录状态为 canceled。仅作用于运行中的部署，队列中的等待项不受影响。
func (e *Engine) Cancel(pid string) error {
	e.mu.Lock()
	rt := e.runtimes[pid]
	e.mu.Unlock()
	if rt == nil {
		return ErrNotRunning
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.cancel == nil {
		return ErrNotRunning
	}
	rt.canceled = true
	rt.cancel()
	return nil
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

// Status 返回项目当前/最近一次部署状态。只读：不为未知项目创建 runtime。
func (e *Engine) Status(pid string) DeployStatus {
	e.mu.Lock()
	rt := e.runtimes[pid]
	e.mu.Unlock()
	if rt == nil {
		return DeployStatus{ProjectID: pid, State: DeployIdle}
	}
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	cp := *rt.status
	cp.Steps = append([]StepStatus(nil), rt.status.Steps...)
	return cp
}

// runDeploy 执行一次完整部署。
func (e *Engine) runDeploy(pid string, rt *runtime, req triggerReq) {
	ts := time.Now().Format("20060102_150405")

	proj, err := e.store.Project(pid)
	if err != nil {
		e.failEarly(pid, rt, ts, req.trigger, "项目配置不存在，部署中止")
		return
	}
	server, err := e.store.Server(proj.ServerID)
	if err != nil {
		e.failEarly(pid, rt, ts, req.trigger, "找不到目标服务器配置")
		return
	}
	var repo *store.Repo
	if !proj.SkipGitSync {
		repo, err = e.store.Repo(proj.RepoID)
		if err != nil {
			e.failEarly(pid, rt, ts, req.trigger, "找不到关联仓库配置（如为非 git 项目请开启「关闭 git 同步」）")
			return
		}
	}

	logPath := filepath.Join(e.projectLogDir(pid), ts+".log")
	_ = os.MkdirAll(e.projectLogDir(pid), 0o755)
	logFile, lfErr := os.Create(logPath)

	// 步骤表：git 同步项目在用户步骤前插入内建「代码同步」。
	const syncStepName = "代码同步"
	offset := 0
	if !proj.SkipGitSync {
		offset = 1
	}
	steps := make([]StepStatus, len(proj.Steps)+offset)
	if offset == 1 {
		steps[0] = StepStatus{Name: syncStepName, Status: StatePending}
	}
	for i, s := range proj.Steps {
		steps[i+offset] = StepStatus{Name: s.Name, Status: StatePending}
	}

	rt.mu.Lock()
	rt.canceled = false
	rt.status = &DeployStatus{
		ProjectID: pid, State: DeployRunning, Trigger: req.trigger,
		StartedAt: time.Now(), LogFile: ts + ".log", Steps: steps,
	}
	rt.mu.Unlock()

	token := ""
	if repo != nil {
		token = repo.Token
	}
	emit := func(line string) {
		line = maskSecret(line, token)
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

	if lfErr != nil {
		emit("⚠ 无法创建日志文件: " + lfErr.Error())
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

	// runStep 执行一条命令：维护状态、超时与取消，返回是否成功。
	runStep := func(i int, name, cwd, cmd string) bool {
		setStep(i, StateRunning, 0)
		emit(fmt.Sprintf("→ [%d/%d] %s", i+1, len(steps), name))
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
		rt.mu.Lock()
		rt.cancel = cancel
		rt.mu.Unlock()
		start := time.Now()
		runErr := client.Run(ctx, cwd, cmd, emit)
		rt.mu.Lock()
		rt.cancel = nil
		canceled := rt.canceled
		rt.mu.Unlock()
		dur := time.Since(start).Seconds()
		deadline := ctx.Err() == context.DeadlineExceeded
		cancel()
		if runErr != nil {
			switch {
			case canceled:
				emit("✗ 已手动取消")
			case deadline:
				emit(fmt.Sprintf("✗ 步骤超时（>%ds）", timeout))
			default:
				emit("✗ " + runErr.Error())
			}
			setStep(i, StateFailed, dur)
			return false
		}
		setStep(i, StateSuccess, dur)
		emit(fmt.Sprintf("✓ %s (%.1fs)", name, dur))
		return true
	}

	failed := false

	// 内建代码同步（含回滚）。
	if offset == 1 {
		branch := resolveBranch(proj.Branch, repo.Branch)
		cmd := syncCommand(proj.Path, branch, *repo)
		if req.rollbackHash != "" {
			emit("→ 回滚到 commit " + req.rollbackHash)
			cmd = rollbackCommand(proj.Path, branch, req.rollbackHash)
		}
		if !runStep(0, syncStepName, "", cmd) {
			failed = true
		}
	} else if req.rollbackHash != "" {
		// API 层已拦截，此处兜底。
		emit("✗ 该项目已关闭 git 同步，不支持回滚")
		failed = true
	}

	envPrefix := buildEnvPrefix(proj.Env)
	for i, step := range proj.Steps {
		idx := i + offset
		// 取消可能落在两个步骤之间（rt.cancel 为 nil 的窗口）：开跑前检查。
		rt.mu.RLock()
		interStepCanceled := rt.canceled
		rt.mu.RUnlock()
		if interStepCanceled {
			failed = true
		}
		if failed {
			setStep(idx, StateSkipped, 0)
			emit(fmt.Sprintf("⤼ [%d/%d] %s — 跳过", idx+1, len(steps), step.Name))
			continue
		}
		if !runStep(idx, step.Name, proj.Path, envPrefix+step.Command) {
			failed = true
		}
	}

	rec := Record{Time: ts, Trigger: req.trigger, LogFile: ts + ".log"}
	rt.mu.RLock()
	wasCanceled := rt.canceled
	rt.mu.RUnlock()
	switch {
	case wasCanceled:
		rec.Status = StateCanceled
		emit("==== 部署已取消 ====")
	case failed:
		rec.Status = StateFailed
		emit("==== 部署失败 ====")
	default:
		rec.Status = StateSuccess
		// 记录 commit hash 与提交说明，供历史展示与回滚。
		rec.Commit, rec.CommitMsg = e.collectCommit(client, proj.Path)
		emit("==== 部署成功 ====")
	}
	e.finish(pid, rt, logFile, rec)
}

// failEarly 在尚未建立连接前失败：广播原因并落一条 failed 历史。
func (e *Engine) failEarly(pid string, rt *runtime, ts, trigger, reason string) {
	e.hub.Publish(pid, "✗ "+reason)
	rt.mu.Lock()
	rt.status = &DeployStatus{ProjectID: pid, State: DeployRunning, Trigger: trigger, StartedAt: time.Now()}
	rt.mu.Unlock()
	e.finish(pid, rt, nil, Record{Time: ts, Trigger: trigger, Status: StateFailed})
}

// CommitHashRe 校验 git hash：引擎用于过滤 env_source 可能输出的 motd 等噪声行，
// API 层用于校验回滚请求中的 hash 参数。
var CommitHashRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// collectCommit 读取部署目录最近一次 commit 的 hash 与提交说明。
// 带 10 秒超时，避免连接僵死时永久卡住项目 worker。
func (e *Engine) collectCommit(client runner, path string) (hash, msg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var lines []string
	_ = client.Run(ctx, "", fmt.Sprintf("git -C %s log -1 --format=%%H%%n%%s", path), func(line string) {
		lines = append(lines, line)
	})
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if CommitHashRe.MatchString(line) {
			hash = line
			if i+1 < len(lines) {
				msg = strings.TrimSpace(lines[i+1])
			}
			return
		}
	}
	return
}

func (e *Engine) finish(pid string, rt *runtime, logFile *os.File, rec Record) {
	rt.mu.Lock()
	if !rt.status.StartedAt.IsZero() {
		rec.Duration = time.Since(rt.status.StartedAt).Seconds()
	}
	rt.mu.Unlock()
	if logFile != nil {
		logFile.Close()
	}
	// 先落历史再复位状态：保证观察到 idle 时历史已可读（测试与前端轮询依赖此顺序）。
	_ = e.appendRecord(pid, rec)
	rt.mu.Lock()
	if len(rt.queue) > 0 {
		rt.status.State = DeployWaiting
	} else {
		rt.status.State = DeployIdle
	}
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
