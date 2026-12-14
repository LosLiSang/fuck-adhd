package notify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/LosLiSang/focus-note/backend/internal/sse"
	"github.com/LosLiSang/focus-note/backend/internal/store"
)

type ChannelResult struct {
	Channel string `json:"channel"`
	Ok      bool   `json:"ok"`
	Detail  string `json:"detail"`
}

type Params struct {
	Title          string
	Body           string
	TodoID         *int64
	ChannelsConfig store.ChannelsConfig
	Hub            *sse.Hub
	Store          *store.Store
	AppURL         string
}

var httpClient = &http.Client{Timeout: 8 * time.Second}

func encodeHeaderUTF8(value string) string {
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] > 0x7e {
			return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
		}
	}
	return value
}

func postReq(ctx context.Context, targetURL string, headers map[string]string, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	snippet := strings.TrimSpace(string(raw))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
	}
	if snippet != "" {
		return fmt.Sprintf("HTTP %d %s", resp.StatusCode, snippet), nil
	}
	return fmt.Sprintf("HTTP %d", resp.StatusCode), nil
}

func Dispatch(ctx context.Context, p Params) []ChannelResult {
	now := time.Now().UnixMilli()
	payload := map[string]any{
		"type":      "reminder",
		"todoId":    p.TodoID,
		"title":     p.Title,
		"body":      p.Body,
		"timestamp": now,
	}

	results := make([]ChannelResult, 0, 7)

	clients := 0
	if p.Hub != nil {
		clients = p.Hub.Broadcast(payload)
	}
	sseDetail := fmt.Sprintf("delivered to %d SSE client(s)", clients)
	if p.Store != nil {
		_, _ = p.Store.AddPushLog(p.TodoID, "sse", true, sseDetail)
	}
	results = append(results, ChannelResult{Channel: "sse", Ok: true, Detail: sseDetail})

	log.Printf("[FocusNote][Notify] %s | %s | %s (SSE clients: %d)",
		time.UnixMilli(now).UTC().Format(time.RFC3339), p.Title, p.Body, clients)

	type task struct {
		name string
		fn   func(context.Context) (string, error)
	}
	var tasks []task
	cfg := p.ChannelsConfig

	if cfg.Ntfy.Enabled {
		tasks = append(tasks, task{
			name: "ntfy",
			fn: func(ctx context.Context) (string, error) {
				u := strings.TrimSpace(cfg.Ntfy.URL)
				if u == "" {
					return "", fmt.Errorf("ntfy url is empty")
				}
				headers := map[string]string{
					"Content-Type": "text/plain; charset=utf-8",
					"Title":        encodeHeaderUTF8(p.Title),
					"Priority":     "urgent",
				}
				if tok := strings.TrimSpace(cfg.Ntfy.Token); tok != "" {
					headers["Authorization"] = "Bearer " + tok
				}
				if appBase := strings.TrimRight(strings.TrimSpace(p.AppURL), "/"); strings.HasPrefix(strings.ToLower(appBase), "http") {
					headers["Click"] = appBase
					if p.TodoID != nil {
						headers["Actions"] = fmt.Sprintf(
							`http, 搞定了, %s/api/todos/%d/done, method=POST, clear=true; http, +15m延后, %s/api/todos/%d/snooze, method=POST, body={"minutes":15}, clear=true`,
							appBase, *p.TodoID, appBase, *p.TodoID,
						)
					}
				}
				return postReq(ctx, u, headers, []byte(p.Body))
			},
		})
	}

	if cfg.Gotify.Enabled {
		tasks = append(tasks, task{
			name: "gotify",
			fn: func(ctx context.Context) (string, error) {
				base := strings.TrimRight(strings.TrimSpace(cfg.Gotify.URL), "/")
				tok := strings.TrimSpace(cfg.Gotify.Token)
				if base == "" || tok == "" {
					return "", fmt.Errorf("gotify url or token is empty")
				}
				endpoint := base + "/message?token=" + url.QueryEscape(tok)
				b, _ := json.Marshal(map[string]any{
					"title":    p.Title,
					"message":  p.Body,
					"priority": 8,
				})
				return postReq(ctx, endpoint, map[string]string{
					"Content-Type": "application/json; charset=utf-8",
				}, b)
			},
		})
	}

	if cfg.Feishu.Enabled {
		tasks = append(tasks, task{
			name: "feishu",
			fn: func(ctx context.Context) (string, error) {
				u := strings.TrimSpace(cfg.Feishu.WebhookURL)
				if u == "" {
					return "", fmt.Errorf("feishu webhookUrl is empty")
				}
				b, _ := json.Marshal(map[string]any{
					"msg_type": "text",
					"content":  map[string]string{"text": p.Title + "\n" + p.Body},
				})
				return postReq(ctx, u, map[string]string{
					"Content-Type": "application/json; charset=utf-8",
				}, b)
			},
		})
	}

	if cfg.Wecom.Enabled {
		tasks = append(tasks, task{
			name: "wecom",
			fn: func(ctx context.Context) (string, error) {
				u := strings.TrimSpace(cfg.Wecom.WebhookURL)
				if u == "" {
					return "", fmt.Errorf("wecom webhookUrl is empty")
				}
				b, _ := json.Marshal(map[string]any{
					"msgtype": "text",
					"text":    map[string]string{"content": p.Title + "\n" + p.Body},
				})
				return postReq(ctx, u, map[string]string{
					"Content-Type": "application/json; charset=utf-8",
				}, b)
			},
		})
	}

	if cfg.Dingtalk.Enabled {
		tasks = append(tasks, task{
			name: "dingtalk",
			fn: func(ctx context.Context) (string, error) {
				u := strings.TrimSpace(cfg.Dingtalk.WebhookURL)
				if u == "" {
					return "", fmt.Errorf("dingtalk webhookUrl is empty")
				}
				b, _ := json.Marshal(map[string]any{
					"msgtype": "text",
					"text":    map[string]string{"content": p.Title + "\n" + p.Body},
				})
				return postReq(ctx, u, map[string]string{
					"Content-Type": "application/json; charset=utf-8",
				}, b)
			},
		})
	}

	if cfg.Webhook.Enabled {
		tasks = append(tasks, task{
			name: "webhook",
			fn: func(ctx context.Context) (string, error) {
				u := strings.TrimSpace(cfg.Webhook.URL)
				if u == "" {
					return "", fmt.Errorf("webhook url is empty")
				}
				headers := map[string]string{
					"Content-Type": "application/json; charset=utf-8",
				}
				if rawHeaders := strings.TrimSpace(cfg.Webhook.HeadersJson); rawHeaders != "" {
					var custom map[string]string
					if err := json.Unmarshal([]byte(rawHeaders), &custom); err != nil {
						return "", fmt.Errorf("invalid webhook headersJson: %w", err)
					}
					for k, v := range custom {
						headers[k] = v
					}
				}
				b, _ := json.Marshal(map[string]any{
					"title":     p.Title,
					"body":      p.Body,
					"todoId":    p.TodoID,
					"timestamp": now,
				})
				return postReq(ctx, u, headers, b)
			},
		})
	}

	if len(tasks) > 0 {
		extResults := make([]ChannelResult, len(tasks))
		var wg sync.WaitGroup
		for i, t := range tasks {
			wg.Add(1)
			go func(idx int, item task) {
				defer wg.Done()
				callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				defer cancel()
				detail, err := item.fn(callCtx)
				ok := err == nil
				if err != nil {
					detail = err.Error()
				}
				if p.Store != nil {
					_, _ = p.Store.AddPushLog(p.TodoID, item.name, ok, detail)
				}
				extResults[idx] = ChannelResult{Channel: item.name, Ok: ok, Detail: detail}
			}(i, t)
		}
		wg.Wait()
		results = append(results, extResults...)
	}

	return results
}
