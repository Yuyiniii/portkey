package api

import "testing"

func TestWebhookLogKeepsLatest20(t *testing.T) {
	l := newWebhookLog()
	for i := 0; i < 25; i++ {
		l.add("p1", "main", "triggered")
	}
	if got := len(l.list("p1")); got != 20 {
		t.Errorf("应保留 20 条，得到 %d", got)
	}
	if got := len(l.list("p2")); got != 0 {
		t.Errorf("未知项目应为空，得到 %d", got)
	}
}

func TestWebhookLogNewestFirst(t *testing.T) {
	l := newWebhookLog()
	l.add("p1", "main", "rejected_secret")
	l.add("p1", "dev", "triggered")
	evs := l.list("p1")
	if evs[0].Result != "triggered" || evs[0].Branch != "dev" {
		t.Errorf("最新事件应在首位: %+v", evs)
	}
}
