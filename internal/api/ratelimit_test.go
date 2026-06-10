// internal/api/ratelimit_test.go
package api

import (
	"testing"
	"time"
)

func TestLoginLimiter(t *testing.T) {
	now := time.Now()
	l := newLoginLimiter()
	l.now = func() time.Time { return now }

	ip := "1.2.3.4"
	for i := 0; i < 4; i++ {
		l.fail(ip)
		if l.blocked(ip) {
			t.Fatalf("第 %d 次失败不应锁定", i+1)
		}
	}
	l.fail(ip) // 第 5 次 → 锁定
	if !l.blocked(ip) {
		t.Fatal("5 次失败应锁定")
	}
	if l.blocked("5.6.7.8") {
		t.Fatal("其他 IP 不应受影响")
	}

	now = now.Add(61 * time.Second) // 锁定期过
	if l.blocked(ip) {
		t.Fatal("60 秒后应解锁")
	}

	l.fail(ip)
	l.reset(ip) // 登录成功清零
	for i := 0; i < 4; i++ {
		l.fail(ip)
	}
	if l.blocked(ip) {
		t.Fatal("reset 后计数应重新累计")
	}
}

func TestLoginLimiterSweep(t *testing.T) {
	now := time.Now()
	l := newLoginLimiter()
	l.now = func() time.Time { return now }

	l.fail("1.1.1.1") // 闲置记录（无锁定）
	l.fail("2.2.2.2") // 即将进入锁定
	for i := 0; i < 4; i++ {
		l.fail("2.2.2.2")
	}
	if !l.blocked("2.2.2.2") {
		t.Fatal("2.2.2.2 应处于锁定")
	}

	now = now.Add(11 * time.Minute) // 全部闲置超过 TTL；2.2.2.2 锁定也已过期
	l.mu.Lock()
	l.sweepLocked()
	l.mu.Unlock()

	l.mu.Lock()
	_, idle := l.fails["1.1.1.1"]
	_, locked := l.fails["2.2.2.2"]
	l.mu.Unlock()
	if idle || locked {
		t.Errorf("闲置记录应被清扫: 1.1.1.1=%v 2.2.2.2=%v", idle, locked)
	}
}
