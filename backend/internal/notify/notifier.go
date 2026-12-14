package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/sse"
	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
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
	RemindCount    int
	ForceBomb      bool
	ChannelsConfig store.ChannelsConfig
	Hub            *sse.Hub
	Store          *store.Store
	AppURL         string
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func parseList(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func computeEscalationLevel(remindCount int, forceBomb bool) int {
	if forceBomb || remindCount >= 3 {
		return 3
	}
	if remindCount == 2 {
		return 2
	}
	return 1
}

func parseClockMinutes(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func inQuietHours(now time.Time, startStr, endStr string) bool {
	sMin, ok1 := parseClockMinutes(startStr)
	eMin, ok2 := parseClockMinutes(endStr)
	if !ok1 || !ok2 || sMin == eMin {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if sMin < eMin {
		return cur >= sMin && cur < eMin
	}
	return cur >= sMin || cur < eMin
}

func signDingTalkWebhook(rawURL, secret string, now time.Time) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return rawURL
	}
	ts := strconv.FormatInt(now.UnixMilli(), 10)
	stringToSign := ts + "\n" + secret
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stringToSign))
	sig := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + "timestamp=" + ts + "&sign=" + sig
}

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
	nowTime := time.Now()
	now := nowTime.UnixMilli()
	level := computeEscalationLevel(p.RemindCount, p.ForceBomb)
	payload := map[string]any{
		"type":        "reminder",
		"todoId":      p.TodoID,
		"title":       p.Title,
		"body":        p.Body,
		"remindCount": p.RemindCount,
		"level":       level,
		"timestamp":   now,
	}

	results := make([]ChannelResult, 0, 9)

	clients := 0
	if p.Hub != nil {
		clients = p.Hub.Broadcast(payload)
	}
	sseDetail := fmt.Sprintf("delivered to %d SSE client(s)", clients)
	if p.Store != nil {
		_, _ = p.Store.AddPushLog(p.TodoID, "sse", true, sseDetail)
	}
	results = append(results, ChannelResult{Channel: "sse", Ok: true, Detail: sseDetail})

	log.Printf("[fuck-adhd][Notify] %s | Lv.%d | %s | %s (SSE clients: %d)",
		time.UnixMilli(now).UTC().Format(time.RFC3339), level, p.Title, p.Body, clients)

	cfg := p.ChannelsConfig
	if !p.ForceBomb && inQuietHours(nowTime, cfg.Escalation.QuietStart, cfg.Escalation.QuietEnd) {
		detail := fmt.Sprintf("skipped external push: quiet hours (%s-%s)", cfg.Escalation.QuietStart, cfg.Escalation.QuietEnd)
		if p.Store != nil {
			_, _ = p.Store.AddPushLog(p.TodoID, "escalation", true, detail)
		}
		results = append(results, ChannelResult{Channel: "escalation", Ok: true, Detail: detail})
		return results
	}

	type task struct {
		name string
		fn   func(context.Context) (string, error)
	}
	var tasks []task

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
				mentioned := parseList(cfg.Wecom.MentionedMobiles)
				if cfg.Escalation.Enabled && level >= 3 && len(mentioned) == 0 {
					mentioned = []string{"@all"}
				}
				textObj := map[string]any{
					"content": p.Title + "\n" + p.Body,
				}
				if len(mentioned) > 0 {
					textObj["mentioned_mobile_list"] = mentioned
				}
				b, _ := json.Marshal(map[string]any{
					"msgtype": "text",
					"text":    textObj,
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
				signedURL := signDingTalkWebhook(u, cfg.Dingtalk.Secret, nowTime)
				atMobiles := parseList(cfg.Dingtalk.AtMobiles)
				isAtAll := cfg.Dingtalk.AtAll || (cfg.Escalation.Enabled && level >= 2)
				content := p.Title + "\n" + p.Body
				if len(atMobiles) > 0 {
					mentions := make([]string, len(atMobiles))
					for i, m := range atMobiles {
						mentions[i] = "@" + m
					}
					content += "\n" + strings.Join(mentions, " ")
				}
				payloadMap := map[string]any{
					"msgtype": "text",
					"text":    map[string]string{"content": content},
					"at": map[string]any{
						"atMobiles": atMobiles,
						"isAtAll":   isAtAll,
					},
				}
				b, _ := json.Marshal(payloadMap)
				return postReq(ctx, signedURL, map[string]string{
					"Content-Type": "application/json; charset=utf-8",
				}, b)
			},
		})
	}

	if cfg.Wechat.Enabled {
		tasks = append(tasks, task{
			name: "wechat",
			fn: func(ctx context.Context) (string, error) {
				return sendPersonalWechat(ctx, cfg.Wechat, p.Title, p.Body, p.AppURL, level)
			},
		})
	}

	if cfg.Email.Enabled {
		startLevel := cfg.Escalation.EmailBombStartLevel
		if startLevel <= 0 {
			startLevel = 1
		}
		effectiveCheck := level
		if p.RemindCount > effectiveCheck {
			effectiveCheck = p.RemindCount
		}
		shouldSendEmail := p.ForceBomb || !cfg.Escalation.Enabled || effectiveCheck >= startLevel
		if shouldSendEmail {
			tasks = append(tasks, task{
				name: "email",
				fn: func(ctx context.Context) (string, error) {
					burst := 1
					if level >= 3 || p.ForceBomb {
						burst = cfg.Email.BombBurst
						if cfg.Escalation.EmailBombBurst > burst {
							burst = cfg.Escalation.EmailBombBurst
						}
						if burst <= 0 {
							burst = 1
						}
					}
					return SendEmailBomb(ctx, cfg.Email, p.Title, p.Body, p.AppURL, level, p.RemindCount, burst)
				},
			})
		}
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
				callCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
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

func sendPersonalWechat(ctx context.Context, cfg store.WechatConfig, title, body, appURL string, level int) (string, error) {
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return "", fmt.Errorf("wechat token/sendKey is empty")
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "serverchan"
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.APIBase), "/")
	mdBody := fmt.Sprintf("### Lv.%d 提醒\n\n**%s**\n\n%s\n\n> 现在只做前 60 秒；做完去客户端点「搞定了」才能停火。", level, title, body)
	if cleanURL := strings.TrimSpace(appURL); cleanURL != "" {
		mdBody += fmt.Sprintf("\n\n[打开 fuck-adhd](%s)", cleanURL)
	}

	headers := map[string]string{"Content-Type": "application/json; charset=utf-8"}
	switch provider {
	case "serverchan":
		if base == "" {
			base = "https://sctapi.ftqq.com"
		}
		endpoint := fmt.Sprintf("%s/%s.send", base, url.PathEscape(token))
		b, _ := json.Marshal(map[string]any{
			"title": title,
			"desp":  mdBody,
		})
		return postReq(ctx, endpoint, headers, b)
	case "pushplus":
		if base == "" {
			base = "https://www.pushplus.plus"
		}
		payload := map[string]any{
			"token":    token,
			"title":    title,
			"content":  mdBody,
			"template": "markdown",
		}
		if topic := strings.TrimSpace(cfg.UID); topic != "" {
			payload["topic"] = topic
		}
		b, _ := json.Marshal(payload)
		return postReq(ctx, base+"/send", headers, b)
	case "wxpusher":
		if base == "" {
			base = "https://wxpusher.zjiecode.com"
		}
		uids := parseList(cfg.UID)
		if len(uids) == 0 {
			return "", fmt.Errorf("wxpusher requires uid (target UID)")
		}
		payload := map[string]any{
			"appToken":    token,
			"summary":     title,
			"content":     mdBody,
			"contentType": 3,
			"uids":        uids,
		}
		if cleanURL := strings.TrimSpace(appURL); cleanURL != "" {
			payload["url"] = cleanURL
		}
		b, _ := json.Marshal(payload)
		return postReq(ctx, base+"/api/send/message", headers, b)
	default:
		return "", fmt.Errorf("unsupported wechat provider: %s", provider)
	}
}
