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
	Title           string
	Body            string
	TodoID          *int64
	RemindCount     int
	ForceBomb       bool
	Quadrant        string
	MaxLevel        int
	AllowExternal   *bool
	AllowEmail      *bool
	EmailSingleOnly bool
	AllowDingtalk   *bool
	DingSingleOnly  bool
	AllowWecom      *bool
	ChannelsConfig  store.ChannelsConfig
	Hub             *sse.Hub
	Store           *store.Store
	AppURL          string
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
	if !p.ForceBomb && p.MaxLevel > 0 && level > p.MaxLevel {
		level = p.MaxLevel
	}
	payload := map[string]any{
		"type":        "reminder",
		"todoId":      p.TodoID,
		"title":       p.Title,
		"body":        p.Body,
		"remindCount": p.RemindCount,
		"level":       level,
		"quadrant":    p.Quadrant,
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
	if !p.ForceBomb && p.AllowExternal != nil && !*p.AllowExternal {
		detail := fmt.Sprintf("skipped external push: quadrant policy (%s)", p.Quadrant)
		if p.Store != nil {
			_, _ = p.Store.AddPushLog(p.TodoID, "policy", true, detail)
		}
		results = append(results, ChannelResult{Channel: "policy", Ok: true, Detail: detail})
		return results
	}
	bypassQuiet := p.ForceBomb || (p.Quadrant == "q1" && cfg.Escalation.QuietBypassQ1)
	if !bypassQuiet && inQuietHours(nowTime, cfg.Escalation.QuietStart, cfg.Escalation.QuietEnd) {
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

	if cfg.Wecom.Enabled && (p.ForceBomb || p.AllowWecom == nil || *p.AllowWecom) {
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

	if cfg.Dingtalk.Enabled && (p.ForceBomb || p.AllowDingtalk == nil || *p.AllowDingtalk) {
		dtCfg := cfg.Dingtalk
		dtLevel := level
		if !p.ForceBomb && p.DingSingleOnly {
			dtCfg.BombBurst = 1
			dtCfg.AtAll = false
			dtLevel = 1
		}
		tasks = append(tasks, task{
			name: "dingtalk",
			fn: func(ctx context.Context) (string, error) {
				return sendDingTalkBomb(ctx, dtCfg, cfg.Escalation, p.Title, p.Body, dtLevel, p.ForceBomb)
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

	if cfg.Email.Enabled && (p.ForceBomb || p.AllowEmail == nil || *p.AllowEmail) {
		startLevel := cfg.Escalation.EmailBombStartLevel
		if startLevel <= 0 {
			startLevel = 1
		}
		effectiveCheck := level
		if p.RemindCount > effectiveCheck {
			effectiveCheck = p.RemindCount
		}
		shouldSendEmail := p.ForceBomb || !cfg.Escalation.Enabled || effectiveCheck >= startLevel || (p.EmailSingleOnly && level >= 2)
		if shouldSendEmail {
			tasks = append(tasks, task{
				name: "email",
				fn: func(ctx context.Context) (string, error) {
					burst := 1
					if !p.EmailSingleOnly && (level >= 3 || p.ForceBomb) {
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
				callCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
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

var dingtalkBurstDelay = 2 * time.Second

func sendDingTalkBomb(ctx context.Context, cfg store.DingtalkConfig, escalation store.EscalationConfig, title, body string, level int, forceBomb bool) (string, error) {
	u := strings.TrimSpace(cfg.WebhookURL)
	if u == "" {
		return "", fmt.Errorf("dingtalk webhookUrl is empty")
	}

	burst := 1
	if forceBomb || level >= 2 {
		burst = cfg.BombBurst
		if burst <= 0 {
			burst = 3
		}
		if burst > 5 {
			burst = 5
		}
	}

	delay := dingtalkBurstDelay
	if delay > 0 && cfg.BombIntervalSec > 0 {
		sec := cfg.BombIntervalSec
		if sec > 10 {
			sec = 10
		}
		delay = time.Duration(sec) * time.Second
	}

	atMobiles := parseList(cfg.AtMobiles)
	isAtAll := cfg.AtAll || (escalation.Enabled && level >= 2)
	atSuffix := ""
	if len(atMobiles) > 0 {
		mentions := make([]string, len(atMobiles))
		for i, m := range atMobiles {
			mentions[i] = "@" + m
		}
		atSuffix = "\n" + strings.Join(mentions, " ")
	}

	for i := 0; i < burst; i++ {
		if i > 0 && delay > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(delay):
			}
		}

		content := title + "\n" + body
		if burst > 1 {
			switch i {
			case 0:
				content = fmt.Sprintf("🔥 [钉钉轰炸 1/%d] %s\n%s", burst, title, body)
			case 1:
				content = fmt.Sprintf("🚨 [钉钉轰炸 2/%d · 别滑走] %s\n还在分心吗？立刻切回来先做 60 秒！", burst, title)
			default:
				content = fmt.Sprintf("💣 [钉钉轰炸 %d/%d · 立即行动] %s\n做完点「完成」或主动延后才会停火！", i+1, burst, title)
			}
		}
		content += atSuffix

		signedURL := signDingTalkWebhook(u, cfg.Secret, time.Now())
		payloadMap := map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": content},
			"at": map[string]any{
				"atMobiles": atMobiles,
				"isAtAll":   isAtAll,
			},
		}
		b, _ := json.Marshal(payloadMap)
		respDetail, err := postReq(ctx, signedURL, map[string]string{
			"Content-Type": "application/json; charset=utf-8",
		}, b)
		if err != nil {
			return "", fmt.Errorf("dingtalk %d/%d: %w", i+1, burst, err)
		}

		// Parse DingTalk JSON errcode even when HTTP status is 200
		if idx := strings.Index(respDetail, "{"); idx >= 0 {
			var dtResp struct {
				ErrCode int    `json:"errcode"`
				ErrMsg  string `json:"errmsg"`
			}
			if jsonErr := json.Unmarshal([]byte(respDetail[idx:]), &dtResp); jsonErr == nil && dtResp.ErrCode != 0 {
				return "", fmt.Errorf("dingtalk errcode %d: %s", dtResp.ErrCode, dtResp.ErrMsg)
			}
		}
	}

	return fmt.Sprintf("sent %d dingtalk msg(s)", burst), nil
}

// TestSingleChannel tests a single notification channel directly in Lv.3 bomb mode.
func TestSingleChannel(ctx context.Context, st *store.Store, cfg store.ChannelsConfig, channel, appURL string) ChannelResult {
	ch := strings.ToLower(strings.TrimSpace(channel))
	callCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()

	title := "🚨🔥 [单通道轰炸测试] 立刻动起来，只做前 60 秒！"
	body := "这是一次定向通道轰炸测试，验证连发与提醒送达效果。"
	var (
		detail string
		err    error
	)

	switch ch {
	case "dingtalk":
		if !cfg.Dingtalk.Enabled {
			err = fmt.Errorf("请先勾选启用钉钉机器人")
		} else {
			detail, err = sendDingTalkBomb(callCtx, cfg.Dingtalk, cfg.Escalation, title, body, 3, true)
		}
	case "email":
		if !cfg.Email.Enabled {
			err = fmt.Errorf("请先勾选启用邮件提醒")
		} else {
			burst := cfg.Email.BombBurst
			if cfg.Escalation.EmailBombBurst > burst {
				burst = cfg.Escalation.EmailBombBurst
			}
			if burst <= 0 {
				burst = 3
			}
			detail, err = SendEmailBomb(callCtx, cfg.Email, title, body, appURL, 3, 3, burst)
		}
	case "wechat":
		if !cfg.Wechat.Enabled {
			err = fmt.Errorf("请先勾选启用个人微信")
		} else {
			detail, err = sendPersonalWechat(callCtx, cfg.Wechat, title, body, appURL, 3)
		}
	case "wecom":
		u := strings.TrimSpace(cfg.Wecom.WebhookURL)
		if !cfg.Wecom.Enabled || u == "" {
			err = fmt.Errorf("请先启用企业微信并填写 Webhook URL")
		} else {
			mentioned := parseList(cfg.Wecom.MentionedMobiles)
			if len(mentioned) == 0 {
				mentioned = []string{"@all"}
			}
			b, _ := json.Marshal(map[string]any{
				"msgtype": "text",
				"text": map[string]any{
					"content":               title + "\n" + body,
					"mentioned_mobile_list": mentioned,
				},
			})
			detail, err = postReq(callCtx, u, map[string]string{
				"Content-Type": "application/json; charset=utf-8",
			}, b)
		}
	default:
		err = fmt.Errorf("unsupported channel: %s", ch)
	}

	ok := err == nil
	if err != nil {
		detail = err.Error()
	}
	if st != nil {
		_, _ = st.AddPushLog(nil, ch, ok, detail)
	}
	return ChannelResult{Channel: ch, Ok: ok, Detail: detail}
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
