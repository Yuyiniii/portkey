// Package hub 提供按主题（通常是 project-id）的日志广播。
// 部署引擎向主题发布日志行，WebSocket handler 订阅并转发给浏览器。
package hub

import "sync"

// Hub 是一个简单的主题订阅广播器。
type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[chan string]struct{}
}

func New() *Hub {
	return &Hub{subs: map[string]map[chan string]struct{}{}}
}

// Subscribe 订阅 topic，返回接收通道和取消函数。
func (h *Hub) Subscribe(topic string) (<-chan string, func()) {
	ch := make(chan string, 256)
	h.mu.Lock()
	if h.subs[topic] == nil {
		h.subs[topic] = map[chan string]struct{}{}
	}
	h.subs[topic][ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		if m := h.subs[topic]; m != nil {
			if _, ok := m[ch]; ok {
				delete(m, ch)
				close(ch)
			}
			if len(m) == 0 {
				delete(h.subs, topic)
			}
		}
		h.mu.Unlock()
	}
	return ch, cancel
}

// Publish 向 topic 的所有订阅者发送 line；订阅者来不及消费时丢弃该行（不阻塞部署）。
func (h *Hub) Publish(topic, line string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[topic] {
		select {
		case ch <- line:
		default:
		}
	}
}
