// internal/api/ratelimit.go
package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	loginMaxFails    = 5
	loginLockTime    = time.Minute
	limiterSweepSize = 4096             // fails 超过该规模时触发闲置清扫
	limiterIdleTTL   = 10 * time.Minute // 闲置多久视为可回收
)

// loginLimiter 按来源 IP 做登录失败限速：连续失败 loginMaxFails 次锁定 loginLockTime。
// 防御公网弱密码扫描；成功登录后清零。
type loginLimiter struct {
	mu    sync.Mutex
	now   func() time.Time // 测试注入
	fails map[string]*failEntry
}

type failEntry struct {
	count       int
	lockedUntil time.Time
	lastFail    time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{now: time.Now, fails: map[string]*failEntry{}}
}

// blocked 返回该 IP 当前是否处于锁定期。
func (l *loginLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.fails[ip]
	return e != nil && l.now().Before(e.lockedUntil)
}

// fail 记一次失败；达到上限则锁定并清零计数。
func (l *loginLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// 分布式扫描会让 fails 按独立 IP 无限增长：规模超限时清扫闲置记录。
	if len(l.fails) > limiterSweepSize {
		l.sweepLocked()
	}
	e := l.fails[ip]
	if e == nil {
		e = &failEntry{}
		l.fails[ip] = e
	}
	e.count++
	e.lastFail = l.now()
	if e.count >= loginMaxFails {
		e.lockedUntil = l.now().Add(loginLockTime)
		e.count = 0
	}
}

// sweepLocked 删除「不在锁定期且已闲置」的记录，防内存膨胀。调用方需持有 l.mu。
func (l *loginLimiter) sweepLocked() {
	cutoff := l.now().Add(-limiterIdleTTL)
	for ip, e := range l.fails {
		if l.now().Before(e.lockedUntil) {
			continue // 锁定中的记录必须保留
		}
		if e.lastFail.Before(cutoff) {
			delete(l.fails, ip)
		}
	}
}

// reset 登录成功后清除该 IP 的记录。
func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, ip)
}

// clientIP 提取来源 IP：优先 X-Forwarded-For 首项（反代场景），否则 RemoteAddr。
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(ip)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
