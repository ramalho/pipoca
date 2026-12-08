package main

import (
	"sync"
	"time"
)

// Message is one chat line.
type Message struct {
	ID   uint64
	User string
	Text string
	Time time.Time
}

// Hub keeps recent history and fans new messages out to subscribers.
type Hub struct {
	mu          sync.Mutex
	max         int
	nextID      uint64
	messages    []Message
	subscribers map[chan Message]struct{}
}

func NewHub(max int) *Hub {
	return &Hub{
		max:         max,
		nextID:      1,
		subscribers: make(map[chan Message]struct{}),
	}
}

// Post stores a message and delivers it to every subscriber.
// A subscriber whose buffer is full misses the message instead of
// stalling everyone else.
func (h *Hub) Post(user, text string) Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := Message{ID: h.nextID, User: user, Text: text, Time: time.Now()}
	h.nextID++
	h.messages = append(h.messages, m)
	if len(h.messages) > h.max {
		h.messages = h.messages[len(h.messages)-h.max:]
	}
	for ch := range h.subscribers {
		select {
		case ch <- m:
		default:
		}
	}
	return m
}

// History returns a copy of the stored messages, oldest first.
func (h *Hub) History() []Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Message(nil), h.messages...)
}

// Subscribe registers a new subscriber and returns, atomically with the
// registration, the stored messages with ID greater than after. If after
// is beyond the last ID issued (e.g. the server restarted), the whole
// history is returned.
func (h *Hub) Subscribe(after uint64) (chan Message, []Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan Message, 64)
	h.subscribers[ch] = struct{}{}
	if after >= h.nextID {
		after = 0
	}
	var backlog []Message
	for _, m := range h.messages {
		if m.ID > after {
			backlog = append(backlog, m)
		}
	}
	return ch, backlog
}

func (h *Hub) Unsubscribe(ch chan Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subscribers, ch)
}
