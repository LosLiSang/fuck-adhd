package scheduler

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/notify"
	"github.com/LosLiSang/fuck-adhd/backend/internal/sse"
	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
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
				log.Printf("[fuck-adhd][Scheduler] tick error: %v", err)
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

	cfg, err := s.store.GetChannelsConfig()
	if err != nil {
		return nil, err
	}

	accelerate := cfg.Escalation.Enabled && cfg.Escalation.AccelerateOnIgnore
	due, err := s.store.ClaimDueTodosWithOptions(nowMs, accelerate)
	if err != nil {
		return nil, err
	}
	if len(due) == 0 {
		return nil, nil
	}

	dispatched := make([]DispatchedItem, 0, len(due))
	for i := range due {
		todo := due[i]
		title, body := formatEscalatedCopy(todo)
		idCopy := todo.ID
		dispatchCount := todo.RemindCount
		if todo.BackoffEnabled {
			dispatchCount = 1
		}
		results := notify.Dispatch(ctx, notify.Params{
			Title:          title,
			Body:           body,
			TodoID:         &idCopy,
			RemindCount:    dispatchCount,
			ChannelsConfig: cfg,
			Hub:            s.hub,
			Store:          s.store,
			AppURL:         s.appURL,
		})
		dispatched = append(dispatched, DispatchedItem{Todo: todo, Results: results})
	}
	return dispatched, nil
}

func formatIntervalCN(mins int) string {
	switch {
	case mins >= 1440 && mins%1440 == 0:
		return fmt.Sprintf("%d 天", mins/1440)
	case mins >= 1440:
		return fmt.Sprintf("%d 天 %d 小时", mins/1440, (mins%1440)/60)
	case mins >= 60 && mins%60 == 0:
		return fmt.Sprintf("%d 小时", mins/60)
	case mins >= 60:
		return fmt.Sprintf("%d 小时 %d 分钟", mins/60, mins%60)
	default:
		return fmt.Sprintf("%d 分钟", mins)
	}
}

func formatEscalatedCopy(todo store.Todo) (string, string) {
	roundTag := ""
	if todo.Round > 1 {
		roundTag = fmt.Sprintf("[第%d回合跟进] ", todo.Round)
	}
	notePrefix := ""
	if cleanNote := strings.TrimSpace(todo.StageNote); cleanNote != "" {
		notePrefix = "上回合：" + cleanNote + " · "
	}
	if todo.BackoffEnabled {
		baseText := "常规提醒"
		if todo.RemindIntervalMin > 0 {
			baseText = formatIntervalCN(todo.RemindIntervalMin)
		}
		return "提醒：" + roundTag + todo.Title,
			fmt.Sprintf("%s指数退避第 %d 次（基础 %s，越往后越不打扰）", notePrefix, todo.RemindCount, baseText)
	}
	switch {
	case todo.RemindCount >= 3:
		return fmt.Sprintf("🚨🔥 %s[第%d次轰炸·别逃避] %s", roundTag, todo.RemindCount, todo.Title),
			notePrefix + "已进入 ADHD 轰炸模式！立刻动起来，做完点「搞定了」或推进「下一回合」才能停火。"
	case todo.RemindCount == 2:
		return fmt.Sprintf("⚠️ %s[第2次催办] %s", roundTag, todo.Title),
			notePrefix + "你已经忽略过 1 次了！别想着完美做完，现在只做前 60 秒。"
	default:
		body := notePrefix + "到点提醒 · 点开处理、推进下回合或延后"
		if todo.RemindIntervalMin > 0 {
			body = fmt.Sprintf("%s每 %s提醒 · 点开处理或推进下回合", notePrefix, formatIntervalCN(todo.RemindIntervalMin))
		}
		return "提醒：" + roundTag + todo.Title, body
	}
}
