package scheduler

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/LosLiSang/focus-note/backend/internal/notify"
	"github.com/LosLiSang/focus-note/backend/internal/sse"
	"github.com/LosLiSang/focus-note/backend/internal/store"
)

type DispatchedItem struct {
	Todo    store.Todo             `json:"todo"`
	Results []notify.ChannelResult `json:"results"`
}

type Scheduler struct {
	store      *store.Store
	hub        *sse.Hub
	appURL     string
	enabled    bool
	intervalMs int
	mu         sync.Mutex
	stopCh     chan struct{}
	stopOnce   sync.Once
}

func Start(st *store.Store, hub *sse.Hub, intervalMs int, appURL string, enabled bool) *Scheduler {
	if intervalMs < 1000 {
		intervalMs = 10000
	}
	s := &Scheduler{
		store:      st,
		hub:        hub,
		appURL:     appURL,
		enabled:    enabled,
		intervalMs: intervalMs,
		stopCh:     make(chan struct{}),
	}
	if enabled {
		go s.loop()
	}
	return s
}

func (s *Scheduler) Enabled() bool {
	return s.enabled
}

func (s *Scheduler) loop() {
	ticker := time.NewTicker(time.Duration(s.intervalMs) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			if _, err := s.Tick(context.Background(), time.Now().UnixMilli()); err != nil {
				log.Printf("[FocusNote][Scheduler] tick error: %v", err)
			}
		}
	}
}

func (s *Scheduler) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
}

func (s *Scheduler) Tick(ctx context.Context, nowMs int64) ([]DispatchedItem, error) {
	if !s.mu.TryLock() {
		return nil, nil
	}
	defer s.mu.Unlock()

	due, err := s.store.ClaimDueTodos(nowMs)
	if err != nil {
		return nil, err
	}
	if len(due) == 0 {
		return nil, nil
	}

	cfg, err := s.store.GetChannelsConfig()
	if err != nil {
		return nil, err
	}

	dispatched := make([]DispatchedItem, 0, len(due))
	for i := range due {
		todo := due[i]
		body := "到点提醒 · 点开处理或延后"
		if todo.RemindIntervalMin > 0 {
			body = fmt.Sprintf("每 %d 分钟提醒 · 点开处理或再延后", todo.RemindIntervalMin)
		}
		idCopy := todo.ID
		results := notify.Dispatch(ctx, notify.Params{
			Title:          "提醒：" + todo.Title,
			Body:           body,
			TodoID:         &idCopy,
			ChannelsConfig: cfg,
			Hub:            s.hub,
			Store:          s.store,
			AppURL:         s.appURL,
		})
		dispatched = append(dispatched, DispatchedItem{Todo: todo, Results: results})
	}
	return dispatched, nil
}
