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
	boolFalse := false
	boolTrue := true
	for i := range due {
		todo := due[i]
		title, body := formatEscalatedCopy(todo)
		idCopy := todo.ID
		quadrant := todo.Quadrant()
		isQ1 := quadrant == "q1"
		dispatchCount := todo.RemindCount
		params := notify.Params{
			Title:          title,
			Body:           body,
			TodoID:         &idCopy,
			RemindCount:    dispatchCount,
			Quadrant:       quadrant,
			ChannelsConfig: cfg,
			Hub:            s.hub,
			Store:          s.store,
			AppURL:         s.appURL,
		}
		switch quadrant {
		case "q1":
			params.MaxLevel = 3
		case "q2":
			params.MaxLevel = 2
			if todo.RemindCount <= 1 {
				params.AllowExternal = &boolFalse
			} else {
				params.AllowExternal = &boolTrue
				params.AllowDingtalk = &boolFalse
				params.AllowWecom = &boolFalse
				params.AllowEmail = &boolTrue
				params.EmailSingleOnly = true
			}
		case "q3":
			params.MaxLevel = 2
			params.AllowExternal = &boolTrue
			params.AllowEmail = &boolFalse
			params.AllowDingtalk = &boolTrue
			params.DingSingleOnly = true
		default: // q4
			params.MaxLevel = 1
			params.AllowExternal = &boolFalse
		}
		if !isQ1 && todo.BackoffEnabled {
			params.RemindCount = 1
			params.MaxLevel = 1
		}
		results := notify.Dispatch(ctx, params)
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

func quadrantPrefix(q string) string {
	switch q {
	case "q1":
		return "[重要·紧急] "
	case "q2":
		return "[重要] "
	case "q3":
		return "[紧急] "
	default:
		return "[佛系] "
	}
}

func formatEscalatedCopy(todo store.Todo) (string, string) {
	q := todo.Quadrant()
	qTag := quadrantPrefix(q)
	roundTag := ""
	if todo.Round > 1 {
		roundTag = fmt.Sprintf("[第%d步跟进] ", todo.Round)
	}
	duePrefix := ""
	if todo.DueAt != nil && *todo.DueAt > 0 {
		duePrefix = fmt.Sprintf("截止 %s · ", time.UnixMilli(*todo.DueAt).Local().Format("01-02"))
	}
	notePrefix := duePrefix
	if cleanNote := strings.TrimSpace(todo.StageNote); cleanNote != "" {
		notePrefix += "上一步：" + cleanNote + " · "
	}
	if q == "q4" || (q != "q1" && todo.BackoffEnabled) {
		baseText := "常规提醒"
		if todo.RemindIntervalMin > 0 {
			baseText = formatIntervalCN(todo.RemindIntervalMin)
		}
		if todo.BackoffEnabled {
			return qTag + "提醒：" + roundTag + todo.Title,
				fmt.Sprintf("%s指数退避第 %d 次（基础 %s，越往后越不打扰）", notePrefix, todo.RemindCount, baseText)
		}
		return qTag + "提醒：" + roundTag + todo.Title,
			fmt.Sprintf("%s低优静默提醒（第 %d 次，基础 %s）", notePrefix, todo.RemindCount, baseText)
	}
	if q == "q1" && todo.RemindCount >= 3 {
		return fmt.Sprintf("🚨🔥 %s%s[第%d次强力催办·别逃避] %s", qTag, roundTag, todo.RemindCount, todo.Title),
			notePrefix + "已进入强力催办（Lv.3）！立刻动起来，做完点「完成」或推进「下一步」才能停火。"
	}
	if todo.RemindCount >= 2 {
		if q == "q2" {
			return fmt.Sprintf("🎯 %s%s[稳步跟进·第%d次] %s", qTag, roundTag, todo.RemindCount, todo.Title),
				notePrefix + "重要但不紧急，封顶温和提醒（Lv.2）：别打断心流，找个整块时间推进下一步。"
		}
		if q == "q3" {
			return fmt.Sprintf("⚡ %s%s[速清催办·第%d次] %s", qTag, roundTag, todo.RemindCount, todo.Title),
				notePrefix + "紧急杂事封顶 Lv.2：顺手清掉，或直接推进「下一步」。"
		}
		return fmt.Sprintf("⚠️ %s%s[第2次催办] %s", qTag, roundTag, todo.Title),
			notePrefix + "你已经忽略过 1 次了！现在只先推进一小步。"
	}
	body := notePrefix + "到点提醒 · 点开处理或推进下一步"
	if todo.RemindIntervalMin > 0 {
		body = fmt.Sprintf("%s每 %s提醒 · 点开处理或推进下一步", notePrefix, formatIntervalCN(todo.RemindIntervalMin))
	}
	return qTag + "提醒：" + roundTag + todo.Title, body
}
