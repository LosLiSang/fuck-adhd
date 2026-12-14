package sse

import (
	"encoding/json"
	"sync"
)

type Hub struct {
	mu      sync.RWMutex
	clients map[chan []byte]struct{}
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[chan []byte]struct{}),
	}
}

func (h *Hub) Add() chan []byte {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) Remove(ch chan []byte) {
	h.mu.Lock()
	if _, ok := h.clients[ch]; ok {
		delete(h.clients, ch)
		close(ch)
	}
	h.mu.Unlock()
}

func (h *Hub) Count() int {
	h.mu.RLock()
	n := len(h.clients)
	h.mu.RUnlock()
	return n
}

func (h *Hub) Broadcast(payload any) int {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	frame := append([]byte("data: "), raw...)
	frame = append(frame, []byte("\n\n")...)

	h.mu.RLock()
	defer h.mu.RUnlock()

	delivered := 0
	for ch := range h.clients {
		select {
		case ch <- frame:
			delivered++
		default:
			// Slow client; drop frame rather than blocking hub
		}
	}
	return delivered
}
