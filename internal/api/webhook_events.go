package api

import (
	"sync"
	"time"
)

// webhookEvent 是一次 webhook 请求的处理结果。内存保留，重启丢失（可接受）。
type webhookEvent struct {
	Time   string `json:"time"`
	Branch string `json:"branch"`
	Result string `json:"result"` // triggered | ignored_branch | ignored_disabled | rejected_secret | rejected_signature | queue_full
}

const maxWebhookEvents = 20

// webhookLog 按项目记录最近的 webhook 事件，解决「push 了为什么没部署」的排查盲区。
type webhookLog struct {
	mu     sync.Mutex
	events map[string][]webhookEvent
}

func newWebhookLog() *webhookLog { return &webhookLog{events: map[string][]webhookEvent{}} }

// add 头插一条事件并截断到上限。
func (l *webhookLog) add(pid, branch, result string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	evs := append([]webhookEvent{{
		Time: time.Now().Format("2006-01-02 15:04:05"), Branch: branch, Result: result,
	}}, l.events[pid]...)
	if len(evs) > maxWebhookEvents {
		evs = evs[:maxWebhookEvents]
	}
	l.events[pid] = evs
}

// list 返回事件副本（新→旧）。
func (l *webhookLog) list(pid string) []webhookEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]webhookEvent(nil), l.events[pid]...)
}
