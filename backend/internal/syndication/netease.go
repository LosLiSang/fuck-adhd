package syndication

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

var neteaseAPIBase = "https://music.163.com"

const (
	neteaseUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
	neteasePresetKey = "0CoJUm6Qyw8W8jud"
	neteaseAESIV     = "0102030405060708"
	neteaseModulus   = "00e0b509f6259df8642dbc35662901477df22677ec152b5ff68ace615bb7b725152b3ab17a876aea8a5aa76d2e417629ec4ee341f56135fccf695280104e0312ecbda92557c93870114af6c9d05c4f7f0c3685b7a46bee255932575cce10b424d813cfe4875d3e82047b97ddef52741d546b8e289dc6935b3ece0462db0a22b8e7"
	neteaseExponent  = 0x010001
	neteaseAlphabet  = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

func resolveNeteaseAuth(cfg store.NeteaseSyndicationConfig) (cookieHeader string, musicU string, csrf string) {
	cookies := parseCookieMap(cfg.Cookie)
	musicU = strings.TrimSpace(cfg.MusicU)
	if musicU == "" {
		musicU = cookies["MUSIC_U"]
	}
	csrf = strings.TrimSpace(cfg.CSRF)
	if csrf == "" {
		csrf = cookies["__csrf"]
	}
	if cookies["os"] == "" {
		cookies["os"] = "pc"
	}
	if musicU != "" {
		cookies["MUSIC_U"] = musicU
	}
	if csrf != "" {
		cookies["__csrf"] = csrf
	}
	parts := make([]string, 0, len(cookies))
	for k, v := range cookies {
		parts = append(parts, k+"="+v)
	}
	cookieHeader = strings.Join(parts, "; ")
	return cookieHeader, musicU, csrf
}

func hasNeteaseCredentials(cfg store.NeteaseSyndicationConfig) bool {
	_, musicU, csrf := resolveNeteaseAuth(cfg)
	return musicU != "" && csrf != ""
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - (len(data) % blockSize)
	pad := bytes.Repeat([]byte{byte(padLen)}, padLen)
	return append(data, pad...)
}

func aesCBCEncryptBase64(plainText, key, iv []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad(plainText, block.BlockSize())
	out := make([]byte, len(padded))
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

func randomSecretKey16() ([]byte, error) {
	buf := make([]byte, 16)
	rnd := make([]byte, 16)
	if _, err := rand.Read(rnd); err != nil {
		return nil, err
	}
	for i := range buf {
		buf[i] = neteaseAlphabet[int(rnd[i])%len(neteaseAlphabet)]
	}
	return buf, nil
}

func rsaEncryptNoPad(secretKey []byte) (string, error) {
	// NetEase weapi reverses the 16-byte secret key and performs raw textbook RSA (m^e mod n).
	rev := make([]byte, len(secretKey))
	for i := range secretKey {
		rev[i] = secretKey[len(secretKey)-1-i]
	}
	m := new(big.Int).SetBytes(rev)
	n, ok := new(big.Int).SetString(neteaseModulus, 16)
	if !ok {
		return "", fmt.Errorf("invalid netease RSA modulus")
	}
	e := big.NewInt(neteaseExponent)
	c := new(big.Int).Exp(m, e, n)
	return fmt.Sprintf("%0256x", c), nil
}

func weapiEncrypt(payload any) (params string, encSecKey string, err error) {
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return "", "", err
	}
	secKey, err := randomSecretKey16()
	if err != nil {
		return "", "", err
	}
	iv := []byte(neteaseAESIV)

	first, err := aesCBCEncryptBase64(rawJSON, []byte(neteasePresetKey), iv)
	if err != nil {
		return "", "", err
	}
	params, err = aesCBCEncryptBase64([]byte(first), secKey, iv)
	if err != nil {
		return "", "", err
	}
	encSecKey, err = rsaEncryptNoPad(secKey)
	if err != nil {
		return "", "", err
	}
	return params, encSecKey, nil
}

func postNeteaseWEAPI(ctx context.Context, cfg store.NeteaseSyndicationConfig, pathWithQuery string, payload any) ([]byte, error) {
	cookieHeader, musicU, csrf := resolveNeteaseAuth(cfg)
	if musicU == "" || csrf == "" {
		return nil, fmt.Errorf("missing NetEase MUSIC_U or __csrf")
	}
	params, encSecKey, err := weapiEncrypt(payload)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("params", params)
	form.Set("encSecKey", encSecKey)

	endpoint := strings.TrimRight(neteaseAPIBase, "/") + pathWithQuery
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookieHeader)
	req.Header.Set("Referer", "https://music.163.com/")
	req.Header.Set("Origin", "https://music.163.com")
	req.Header.Set("User-Agent", neteaseUserAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("netease HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func VerifyNetease(ctx context.Context, cfg store.NeteaseSyndicationConfig) (string, error) {
	_, _, csrf := resolveNeteaseAuth(cfg)
	body, err := postNeteaseWEAPI(ctx, cfg, "/weapi/w/nuser/account/get", map[string]any{
		"csrf_token": csrf,
	})
	if err != nil {
		return "", err
	}
	var parsed struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Account *struct {
			ID int64 `json:"id"`
		} `json:"account"`
		Profile *struct {
			UserID   int64  `json:"userId"`
			Nickname string `json:"nickname"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode netease account response: %w", err)
	}
	if parsed.Code != 200 {
		return "", fmt.Errorf("netease verify error %d: %s", parsed.Code, parsed.Message)
	}
	if parsed.Profile != nil && parsed.Profile.Nickname != "" {
		return fmt.Sprintf("%s (uid=%d)", parsed.Profile.Nickname, parsed.Profile.UserID), nil
	}
	if parsed.Account != nil && parsed.Account.ID != 0 {
		return fmt.Sprintf("uid=%d", parsed.Account.ID), nil
	}
	return "", fmt.Errorf("netease account not logged in: %s", strings.TrimSpace(string(body)))
}

func PublishNetease(ctx context.Context, cfg store.NeteaseSyndicationConfig, content string) (string, error) {
	_, _, csrf := resolveNeteaseAuth(cfg)
	path := "/weapi/share/friends/resource?csrf_token=" + url.QueryEscape(csrf)
	body, err := postNeteaseWEAPI(ctx, cfg, path, map[string]any{
		"type":       "noresource",
		"msg":        strings.TrimSpace(content),
		"id":         "",
		"csrf_token": csrf,
	})
	if err != nil {
		return "", err
	}
	var parsed struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
		ID      any    `json:"id"`
		Event   *struct {
			ID any `json:"id"`
		} `json:"event"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode netease publish response: %w", err)
	}
	if parsed.Code != 200 {
		errTxt := parsed.Message
		if errTxt == "" {
			errTxt = parsed.Msg
		}
		return "", fmt.Errorf("netease publish error %d: %s", parsed.Code, errTxt)
	}
	eventID := stringifyEventID(parsed.ID)
	if eventID == "" && parsed.Event != nil {
		eventID = stringifyEventID(parsed.Event.ID)
	}
	if eventID != "" {
		return "https://music.163.com/#/event?id=" + eventID, nil
	}
	return "https://music.163.com/#/my/m/music/event", nil
}

func stringifyEventID(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		if val > 0 {
			return fmt.Sprintf("%.0f", val)
		}
	case int64:
		if val > 0 {
			return fmt.Sprintf("%d", val)
		}
	}
	return ""
}
