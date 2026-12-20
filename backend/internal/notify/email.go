package notify

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

type smtpPayload struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	To       []string
	UseTLS   bool
	RawMsg   []byte
	Subject  string
}

var (
	smtpDeliverFn   = deliverSMTP
	emailBurstDelay = 1500 * time.Millisecond
)

func parseSMTPAddress(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if addr, err := mail.ParseAddress(trimmed); err == nil && addr.Address != "" {
		return addr.Address
	}
	return strings.Trim(trimmed, "<>")
}

func parseRecipients(raw string) []string {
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

func escalationBadge(level int) (label string, bg string) {
	switch {
	case level >= 3:
		return "LV.3 🔥 紧急邮件提醒", "#FF2D6B"
	case level == 2:
		return "LV.2 ⚠️ 加压催办", "#FF8A00"
	default:
		return "LV.1 ⏰ 定时提醒", "#C8FF00"
	}
}

func buildBombHTML(title, body, appURL string, level, idx, total, remindCount int) string {
	badgeText, badgeBg := escalationBadge(level)
	textColor := "#FFFFFF"
	if level <= 1 {
		textColor = "#161614"
	}
	actionBlock := ""
	if cleanURL := strings.TrimSpace(appURL); strings.HasPrefix(strings.ToLower(cleanURL), "http") {
		escapedURL := html.EscapeString(cleanURL)
		actionBlock = fmt.Sprintf(
			`<p style="margin:20px 0 0;"><a href="%s" style="display:inline-block;background:#C8FF00;color:#161614;font-weight:900;text-decoration:none;padding:12px 18px;border:3px solid #161614;box-shadow:4px 4px 0 #161614;">立即打开 fuck-adhd 处理 ↗</a></p>`,
			escapedURL,
		)
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="margin:0;padding:20px;background:#FFFBEB;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;color:#161614;">
  <div style="max-width:560px;margin:0 auto;background:#FFFFFF;border:3px solid #161614;box-shadow:6px 6px 0 #161614;padding:20px;">
    <div style="display:inline-block;background:%s;color:%s;border:2px solid #161614;padding:4px 10px;font-weight:900;font-size:12px;letter-spacing:0.05em;">%s · 连发 %d/%d</div>
    <h1 style="margin:14px 0 8px;font-size:22px;line-height:1.3;font-weight:900;">%s</h1>
    <p style="margin:0 0 14px;font-size:15px;line-height:1.6;font-weight:600;color:#27272A;">%s</p>
    <div style="background:#F4F4F5;border:2px solid #161614;padding:12px;font-size:13px;line-height:1.6;">
      <strong>🧠 反拖延微行动（只需 60 秒）：</strong><br/>
      别去想“一次做完”。现在只打开文档 / 工具，完成最前面 1 分钟的动作；或者直接打开客户端点「搞定了」停火（当前累计忽略/提醒次数：<strong>%d</strong>）。
    </div>
    %s
  </div>
</body>
</html>`,
		badgeBg, textColor, html.EscapeString(badgeText), idx, total,
		html.EscapeString(title),
		html.EscapeString(body),
		remindCount,
		actionBlock,
	)
}

func deliverSMTP(ctx context.Context, msg smtpPayload) error {
	addr := net.JoinHostPort(msg.Host, fmt.Sprintf("%d", msg.Port))
	dialer := &net.Dialer{Timeout: 8 * time.Second}

	var client *smtp.Client
	useImplicitTLS := msg.Port == 465 || (msg.UseTLS && msg.Port != 587)
	if useImplicitTLS {
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{
			ServerName: msg.Host,
			MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			return fmt.Errorf("tls dial %s: %w", addr, err)
		}
		c, err := smtp.NewClient(conn, msg.Host)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("smtp client: %w", err)
		}
		client = c
	} else {
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("tcp dial %s: %w", addr, err)
		}
		c, err := smtp.NewClient(conn, msg.Host)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("smtp client: %w", err)
		}
		client = c
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: msg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				_ = client.Close()
				return fmt.Errorf("starttls: %w", err)
			}
		}
	}
	defer func() { _ = client.Close() }()

	if msg.Username != "" && msg.Password != "" {
		auth := smtp.PlainAuth("", msg.Username, msg.Password, msg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(parseSMTPAddress(msg.From)); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}
	for _, rcpt := range msg.To {
		if err := client.Rcpt(parseSMTPAddress(rcpt)); err != nil {
			return fmt.Errorf("smtp RCPT TO %s: %w", rcpt, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := w.Write(msg.RawMsg); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return client.Quit()
}

// SendEmailBomb sends 1..5 non-threaded high-priority HTML emails via SMTP.
func SendEmailBomb(ctx context.Context, cfg store.EmailConfig, title, body, appURL string, level, remindCount, burst int) (string, error) {
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" {
		return "", fmt.Errorf("smtpHost is empty")
	}
	port := cfg.SMTPPort
	if port <= 0 {
		port = 465
	}
	to := parseRecipients(cfg.To)
	if len(to) == 0 {
		return "", fmt.Errorf("email recipient (to) is empty")
	}
	from := strings.TrimSpace(cfg.From)
	if from == "" {
		from = strings.TrimSpace(cfg.Username)
	}
	if from == "" {
		return "", fmt.Errorf("email from / username is empty")
	}

	if burst <= 0 {
		burst = cfg.BombBurst
	}
	if burst <= 0 {
		burst = 1
	}
	if burst > 5 {
		burst = 5
	}

	delay := emailBurstDelay
	if delay > 0 && cfg.BombIntervalSec > 0 {
		sec := cfg.BombIntervalSec
		if sec > 10 {
			sec = 10
		}
		delay = time.Duration(sec) * time.Second
	}

	for i := 0; i < burst; i++ {
		if i > 0 && delay > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(delay):
			}
		}

		now := time.Now()
		prefix := ""
		if burst > 1 {
			prefix = fmt.Sprintf("[邮件提醒 %d/%d %s] ", i+1, burst, now.Format("15:04:05"))
		}
		subject := prefix + title
		msgID := fmt.Sprintf("<fuck-adhd-%d-%d@local>", now.UnixNano(), i+1)
		htmlBody := buildBombHTML(title, body, appURL, level, i+1, burst, remindCount)

		var raw strings.Builder
		raw.WriteString("From: " + from + "\r\n")
		raw.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
		raw.WriteString("Subject: " + encodeHeaderUTF8(subject) + "\r\n")
		raw.WriteString("Message-ID: " + msgID + "\r\n")
		raw.WriteString("Date: " + now.Format(time.RFC1123Z) + "\r\n")
		raw.WriteString("X-Priority: 1 (Highest)\r\n")
		raw.WriteString("Importance: High\r\n")
		raw.WriteString("MIME-Version: 1.0\r\n")
		raw.WriteString("Content-Type: text/html; charset=UTF-8\r\n\r\n")
		raw.WriteString(htmlBody)

		err := smtpDeliverFn(ctx, smtpPayload{
			Host:     host,
			Port:     port,
			Username: strings.TrimSpace(cfg.Username),
			Password: cfg.Password,
			From:     from,
			To:       to,
			UseTLS:   cfg.UseTLS,
			RawMsg:   []byte(raw.String()),
			Subject:  subject,
		})
		if err != nil {
			return "", fmt.Errorf("email %d/%d failed: %w", i+1, burst, err)
		}
	}

	return fmt.Sprintf("sent %d email(s) to %s", burst, strings.Join(to, ",")), nil
}
