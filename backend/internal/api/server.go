package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/admin"
	"github.com/LosLiSang/fuck-adhd/backend/internal/config"
	"github.com/LosLiSang/fuck-adhd/backend/internal/notify"
	"github.com/LosLiSang/fuck-adhd/backend/internal/scheduler"
	"github.com/LosLiSang/fuck-adhd/backend/internal/sse"
	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
	"github.com/LosLiSang/fuck-adhd/backend/internal/syndication"
)

type Server struct {
	cfg       config.Config
	store     *store.Store
	hub       *sse.Hub
	scheduler *scheduler.Scheduler
	staticFS  fs.FS
	mux       *http.ServeMux
	startedAt time.Time
}

func NewServer(cfg config.Config, st *store.Store, hub *sse.Hub, sched *scheduler.Scheduler, distFS fs.FS) *Server {
	subFS, err := fs.Sub(distFS, "dist")
	if err != nil {
		subFS = distFS
	}
	s := &Server{
		cfg:       cfg,
		store:     st,
		hub:       hub,
		scheduler: sched,
		staticFS:  subFS,
		mux:       http.NewServeMux(),
		startedAt: time.Now(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) Scheduler() *scheduler.Scheduler {
	return s.scheduler
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)

	s.mux.HandleFunc("GET /api/events", s.withAuth(s.handleSSE))

	s.mux.HandleFunc("GET /api/memos", s.withAuth(s.handleListMemos))
	s.mux.HandleFunc("POST /api/memos", s.withAuth(s.handleCreateMemo))
	s.mux.HandleFunc("GET /api/memos/export.md", s.withAuth(s.handleExportMemos))
	s.mux.HandleFunc("PATCH /api/memos/{id}", s.withAuth(s.handleUpdateMemo))
	s.mux.HandleFunc("DELETE /api/memos/{id}", s.withAuth(s.handleDeleteMemo))
	s.mux.HandleFunc("POST /api/memos/{id}/syndicate", s.withAuth(s.handleSyndicateMemo))
	s.mux.HandleFunc("POST /api/uploads", s.withAuth(s.handleUploadImage))
	s.mux.HandleFunc("GET /api/uploads/{filename}", s.handleGetUpload)

	s.mux.HandleFunc("GET /api/todos", s.withAuth(s.handleListTodos))
	s.mux.HandleFunc("POST /api/todos", s.withAuth(s.handleCreateTodo))
	s.mux.HandleFunc("PATCH /api/todos/{id}", s.withAuth(s.handleUpdateTodo))
	s.mux.HandleFunc("DELETE /api/todos/{id}", s.withAuth(s.handleDeleteTodo))
	s.mux.HandleFunc("POST /api/todos/{id}/done", s.withAuth(s.handleCompleteTodo))
	s.mux.HandleFunc("POST /api/todos/{id}/reopen", s.withAuth(s.handleReopenTodo))
	s.mux.HandleFunc("POST /api/todos/{id}/snooze", s.withAuth(s.handleSnoozeTodo))
	s.mux.HandleFunc("POST /api/todos/{id}/next-round", s.withAuth(s.handleNextRoundTodo))
	s.mux.HandleFunc("POST /api/todos/{id}/remind-now", s.withAuth(s.handleRemindNow))

	s.mux.HandleFunc("GET /api/settings/channels", s.withAuth(s.handleGetChannels))
	s.mux.HandleFunc("PUT /api/settings/channels", s.withAuth(s.handleSaveChannels))
	s.mux.HandleFunc("POST /api/settings/channels/test", s.withAuth(s.handleTestChannels))
	s.mux.HandleFunc("POST /api/admin/channels/{channel}/test", s.withAuth(s.handleAdminTestSingleChannel))
	s.mux.HandleFunc("GET /api/push-logs", s.withAuth(s.handleListPushLogs))

	s.mux.HandleFunc("GET /api/settings/syndication", s.withAuth(s.handleGetSyndication))
	s.mux.HandleFunc("PUT /api/settings/syndication", s.withAuth(s.handleSaveSyndication))

	s.mux.HandleFunc("GET /admin", admin.ServeHTML)
	s.mux.HandleFunc("GET /api/admin/overview", s.withAuth(s.handleAdminOverview))
	s.mux.HandleFunc("POST /api/admin/scheduler/tick", s.withAuth(s.handleAdminSchedulerTick))
	s.mux.HandleFunc("GET /api/admin/backup.db", s.withAuth(s.handleAdminBackupDB))
	s.mux.HandleFunc("GET /api/admin/syndications", s.withAuth(s.handleAdminListSyndications))
	s.mux.HandleFunc("POST /api/admin/syndications/{id}/retry", s.withAuth(s.handleAdminRetrySyndication))
	s.mux.HandleFunc("POST /api/admin/syndication/{platform}/verify", s.withAuth(s.handleAdminVerifySyndication))
	s.mux.HandleFunc("POST /api/admin/syndication/{platform}/test", s.withAuth(s.handleAdminTestSyndication))

	s.mux.HandleFunc("/", s.handleStatic)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func readJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 512*1024))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	return json.Unmarshal(body, dst)
}

func timingSafeEqual(a, b string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Server) isAuthorized(r *http.Request) bool {
	tok := s.cfg.AuthToken
	if tok == "" {
		return true
	}
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		if timingSafeEqual(strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")), tok) {
			return true
		}
	}
	if c, err := r.Cookie("fn_token"); err == nil {
		if val, uErr := url.QueryUnescape(c.Value); uErr == nil {
			if timingSafeEqual(val, tok) {
				return true
			}
		} else if timingSafeEqual(c.Value, tok) {
			return true
		}
	}
	if q := r.URL.Query().Get("token"); q != "" {
		if timingSafeEqual(q, tok) {
			return true
		}
	}
	return false
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAuthorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":        "Unauthorized",
				"authRequired": true,
			})
			return
		}
		next(w, r)
	}
}

func parseID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"authRequired":     s.cfg.AuthToken != "",
		"authorized":       s.isAuthorized(r),
		"schedulerEnabled": s.scheduler.Enabled(),
		"sseClients":       s.hub.Count(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	if s.cfg.AuthToken == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if !timingSafeEqual(body.Token, s.cfg.AuthToken) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "口令不对，再核对一下"})
		return
	}
	cookie := &http.Cookie{
		Name:     "fn_token",
		Value:    url.QueryEscape(s.cfg.AuthToken),
		Path:     "/",
		MaxAge:   2592000,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	}
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Streaming unsupported"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := s.hub.Add()
	defer s.hub.Remove(ch)

	initPayload, _ := json.Marshal(map[string]any{
		"type":      "connected",
		"timestamp": time.Now().UnixMilli(),
	})
	_, _ = fmt.Fprintf(w, "data: %s\n\n", initPayload)
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleListMemos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	memos, err := s.store.ListMemos(q, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"memos": memos})
}

func (s *Server) handleCreateMemo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	memo, err := s.store.CreateMemo(body.Content)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrInvalid) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"memo": memo})
}

func (s *Server) handleUpdateMemo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid memo id"})
		return
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	memo, err := s.store.UpdateMemo(id, body.Content)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		} else if errors.Is(err, store.ErrInvalid) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"memo": memo})
}

func (s *Server) handleDeleteMemo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid memo id"})
		return
	}
	if err := s.store.DeleteMemo(id); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleExportMemos(w http.ResponseWriter, r *http.Request) {
	md, err := s.store.ExportMemosMarkdown()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="fuck-adhd-memos.md"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(md))
}

func (s *Server) handleSyndicateMemo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid memo id"})
		return
	}
	var body struct {
		Platforms []string `json:"platforms"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	if len(body.Platforms) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "至少选择一个分发平台"})
		return
	}
	memo, err := s.store.GetMemo(id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	results, err := syndication.SyndicateMemo(r.Context(), s.store, memo, body.Platforms)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	updated, _ := s.store.GetMemo(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"syndications": results,
		"memo":         updated,
	})
}

func (s *Server) uploadsDir() string {
	return filepath.Join(filepath.Dir(s.store.DBPath()), "uploads")
}

func isSafeUploadFilename(name string) bool {
	if name == "" || len(name) > 128 || strings.Contains(name, "..") {
		return false
	}
	if filepath.Base(name) != name {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func (s *Server) handleUploadImage(w http.ResponseWriter, r *http.Request) {
	const maxUploadBytes = 10 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+4096)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片体积不能超过 10MB"})
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 file 字段"})
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取图片失败"})
		return
	}
	if len(data) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片内容为空"})
		return
	}
	if len(data) > maxUploadBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片体积不能超过 10MB"})
		return
	}

	mimeType := http.DetectContentType(data)
	var ext string
	switch mimeType {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅支持 PNG / JPG / WEBP / GIF 图片"})
		return
	}

	rnd := make([]byte, 4)
	_, _ = rand.Read(rnd)
	filename := fmt.Sprintf("%d-%s%s", time.Now().UnixMilli(), hex.EncodeToString(rnd), ext)

	dir := s.uploadsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	target := filepath.Join(dir, filename)
	if err := os.WriteFile(target, data, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"url":         "/api/uploads/" + filename,
		"filename":    filename,
		"contentType": mimeType,
		"size":        len(data),
	})
}

func (s *Server) handleGetUpload(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if !isSafeUploadFilename(filename) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid upload filename"})
		return
	}
	target := filepath.Join(s.uploadsDir(), filename)
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Upload not found"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, target)
}

func (s *Server) handleListTodos(w http.ResponseWriter, r *http.Request) {
	includeDone := r.URL.Query().Get("includeDone") == "1"
	todos, err := s.store.ListTodos(includeDone)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todos": todos})
}

func parseDueDateString(raw string) (*int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		endOfDay := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local).UnixMilli()
		return &endOfDay, true
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", s, time.Local); err == nil {
		ms := t.UnixMilli()
		return &ms, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		ms := t.UnixMilli()
		return &ms, true
	}
	return nil, false
}

func (s *Server) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title             string `json:"title"`
		RemindIntervalMin *int   `json:"remindIntervalMin"`
		RemindIntervalAlt *int   `json:"remind_interval_min"`
		BackoffEnabled    *bool  `json:"backoffEnabled"`
		BackoffAlt        *bool  `json:"backoff_enabled"`
		IsImportant       *bool  `json:"isImportant"`
		IsImportantAlt    *bool  `json:"is_important"`
		IsUrgent          *bool  `json:"isUrgent"`
		IsUrgentAlt       *bool  `json:"is_urgent"`
		DueAt             *int64 `json:"dueAt"`
		DueAtAlt          *int64 `json:"due_at"`
		DueDate           string `json:"dueDate"`
		DueDateAlt        string `json:"due_date"`
		NextRemindAt      *int64 `json:"nextRemindAt"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	impPtr := body.IsImportant
	if impPtr == nil {
		impPtr = body.IsImportantAlt
	}
	urgPtr := body.IsUrgent
	if urgPtr == nil {
		urgPtr = body.IsUrgentAlt
	}
	dueAtPtr := body.DueAt
	if dueAtPtr == nil {
		dueAtPtr = body.DueAtAlt
	}
	if dueAtPtr == nil {
		rawDate := body.DueDate
		if rawDate == "" {
			rawDate = body.DueDateAlt
		}
		if parsed, ok := parseDueDateString(rawDate); ok {
			dueAtPtr = parsed
		}
	}
	hasDueAt := dueAtPtr != nil && *dueAtPtr > 0
	if !hasDueAt {
		dueAtPtr = nil
	}

	isImportant := false
	isUrgent := true
	if impPtr != nil || urgPtr != nil || hasDueAt {
		isImportant = impPtr != nil && *impPtr
		isUrgent = (urgPtr != nil && *urgPtr) || hasDueAt
	}
	quadrant := store.QuadrantOf(isImportant, isUrgent)

	intervalPtr := body.RemindIntervalMin
	if intervalPtr == nil {
		intervalPtr = body.RemindIntervalAlt
	}
	var interval int
	if intervalPtr != nil {
		interval = *intervalPtr
	} else {
		switch quadrant {
		case "q1":
			interval = 15
		case "q2":
			interval = 360
		case "q3":
			interval = 60
		default:
			interval = 4320
		}
	}

	backoffPtr := body.BackoffEnabled
	if backoffPtr == nil {
		backoffPtr = body.BackoffAlt
	}
	backoff := false
	if backoffPtr != nil {
		backoff = *backoffPtr
	} else if quadrant == "q4" {
		backoff = true
	}
	if quadrant == "q1" {
		backoff = false
	}

	todo, err := s.store.CreateTodoFull(body.Title, interval, backoff, isImportant, isUrgent, dueAtPtr, body.NextRemindAt)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrInvalid) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"todo": todo})
}

func (s *Server) handleUpdateTodo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	var body struct {
		Title             *string `json:"title"`
		RemindIntervalMin *int    `json:"remindIntervalMin"`
		RemindIntervalAlt *int    `json:"remind_interval_min"`
		BackoffEnabled    *bool   `json:"backoffEnabled"`
		BackoffAlt        *bool   `json:"backoff_enabled"`
		IsImportant       *bool   `json:"isImportant"`
		IsImportantAlt    *bool   `json:"is_important"`
		IsUrgent          *bool   `json:"isUrgent"`
		IsUrgentAlt       *bool   `json:"is_urgent"`
		DueAt             *int64  `json:"dueAt"`
		DueAtAlt          *int64  `json:"due_at"`
		DueDate           string  `json:"dueDate"`
		DueDateAlt        string  `json:"due_date"`
		ClearDueAt        bool    `json:"clearDueAt"`
		NextRemindAt      *int64  `json:"nextRemindAt"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	intervalPtr := body.RemindIntervalMin
	if intervalPtr == nil {
		intervalPtr = body.RemindIntervalAlt
	}
	backoffPtr := body.BackoffEnabled
	if backoffPtr == nil {
		backoffPtr = body.BackoffAlt
	}
	impPtr := body.IsImportant
	if impPtr == nil {
		impPtr = body.IsImportantAlt
	}
	urgPtr := body.IsUrgent
	if urgPtr == nil {
		urgPtr = body.IsUrgentAlt
	}
	dueAtPtr := body.DueAt
	if dueAtPtr == nil {
		dueAtPtr = body.DueAtAlt
	}
	if dueAtPtr == nil {
		rawDate := body.DueDate
		if rawDate == "" {
			rawDate = body.DueDateAlt
		}
		if parsed, ok := parseDueDateString(rawDate); ok {
			dueAtPtr = parsed
		}
	}
	todo, err := s.store.UpdateTodoFull(id, body.Title, intervalPtr, backoffPtr, impPtr, urgPtr, dueAtPtr, body.ClearDueAt, body.NextRemindAt)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		} else if errors.Is(err, store.ErrInvalid) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func (s *Server) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	if err := s.store.DeleteTodo(id); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCompleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	todo, err := s.store.CompleteTodo(id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func (s *Server) handleReopenTodo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	todo, err := s.store.ReopenTodo(id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func (s *Server) handleSnoozeTodo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	var body struct {
		Minutes int `json:"minutes"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	todo, err := s.store.SnoozeTodo(id, body.Minutes)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func (s *Server) handleNextRoundTodo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	var body struct {
		Note         string  `json:"note"`
		AfterMinutes int     `json:"afterMinutes"`
		AfterHours   float64 `json:"afterHours"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	afterMin := body.AfterMinutes
	if afterMin <= 0 && body.AfterHours > 0 {
		afterMin = int(math.Round(body.AfterHours * 60))
	}
	if afterMin <= 0 {
		afterMin = 120
	}
	todo, err := s.store.NextRoundTodo(id, body.Note, afterMin)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func (s *Server) handleRemindNow(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid todo id"})
		return
	}
	var body struct {
		ForceBomb bool `json:"forceBomb"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	todo, err := s.store.GetTodo(id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	cfg, err := s.store.GetChannelsConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	title := "提醒：" + todo.Title
	msgBody := "手动戳一下提醒 · 点开处理或延后"
	remindCount := todo.RemindCount
	if remindCount < 1 {
		remindCount = 1
	}
	if body.ForceBomb {
		title = "🚨🔥 [手动立即轰炸] " + todo.Title
		msgBody = "已手动触发 Lv.3 痛感轰炸：别拖了，先做 60 秒！"
		remindCount = 3
	}
	idCopy := todo.ID
	results := notify.Dispatch(r.Context(), notify.Params{
		Title:          title,
		Body:           msgBody,
		TodoID:         &idCopy,
		RemindCount:    remindCount,
		ForceBomb:      body.ForceBomb,
		ChannelsConfig: cfg,
		Hub:            s.hub,
		Store:          s.store,
		AppURL:         s.cfg.AppURL,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"results": results,
	})
}

func (s *Server) handleGetChannels(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetChannelsConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": cfg})
}

func (s *Server) handleSaveChannels(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channels *store.ChannelsConfig `json:"channels"`
	}
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 512*1024))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Failed to read body"})
		return
	}
	_ = r.Body.Close()

	var cfg store.ChannelsConfig
	if err := json.Unmarshal(rawBytes, &body); err == nil && body.Channels != nil {
		cfg = *body.Channels
	} else if err := json.Unmarshal(rawBytes, &cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}

	saved, err := s.store.SaveChannelsConfig(cfg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": saved})
}

func (s *Server) handleTestChannels(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channels  *store.ChannelsConfig `json:"channels"`
		ForceBomb bool                  `json:"forceBomb"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	var cfg store.ChannelsConfig
	var err error
	if body.Channels != nil {
		cfg, err = s.store.SaveChannelsConfig(*body.Channels)
	} else {
		cfg, err = s.store.GetChannelsConfig()
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	title := "fuck-adhd 测试提醒"
	msgBody := "多端推送通道测试成功，现在这个提醒是通的。"
	remindCount := 1
	if body.ForceBomb {
		title = "🚨🔥 [Lv.3 模拟轰炸测试] 立刻动起来，只做前 60 秒！"
		msgBody = "这是一次 ADHD 痛感轰炸测试：邮件连发 + 钉钉 @人 + 微信强提醒全部已点火。"
		remindCount = 3
	}
	results := notify.Dispatch(r.Context(), notify.Params{
		Title:          title,
		Body:           msgBody,
		TodoID:         nil,
		RemindCount:    remindCount,
		ForceBomb:      body.ForceBomb,
		ChannelsConfig: cfg,
		Hub:            s.hub,
		Store:          s.store,
		AppURL:         s.cfg.AppURL,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"results": results,
	})
}

func (s *Server) handleAdminTestSingleChannel(w http.ResponseWriter, r *http.Request) {
	channel := strings.ToLower(strings.TrimSpace(r.PathValue("channel")))
	var body struct {
		Channels *store.ChannelsConfig `json:"channels"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	var (
		cfg store.ChannelsConfig
		err error
	)
	if body.Channels != nil {
		cfg, err = s.store.SaveChannelsConfig(*body.Channels)
	} else {
		cfg, err = s.store.GetChannelsConfig()
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	res := notify.TestSingleChannel(r.Context(), s.store, cfg, channel, s.cfg.AppURL)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      res.Ok,
		"channel": res.Channel,
		"detail":  res.Detail,
	})
}

func (s *Server) handleListPushLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, err := s.store.ListPushLogs(limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) handleGetSyndication(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetSyndicationConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"syndication": cfg})
}

func (s *Server) handleSaveSyndication(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Syndication *store.SyndicationConfig `json:"syndication"`
	}
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 512*1024))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Failed to read body"})
		return
	}
	_ = r.Body.Close()

	cfg := store.DefaultSyndicationConfig()
	if err := json.Unmarshal(rawBytes, &body); err == nil && body.Syndication != nil {
		cfg = *body.Syndication
	} else if err := json.Unmarshal(rawBytes, &cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}

	saved, err := s.store.SaveSyndicationConfig(cfg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"syndication": saved})
}

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.CountStats()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"listen_addr":       s.cfg.Host + ":" + s.cfg.Port,
		"db_path":           s.store.DBPath(),
		"auth_required":     s.cfg.AuthToken != "",
		"scheduler_enabled": s.scheduler.Enabled(),
		"sse_clients":       s.hub.Count(),
		"started_at":        s.startedAt.UnixMilli(),
		"uptime_sec":        int64(time.Since(s.startedAt).Seconds()),
		"stats":             stats,
	})
}

func (s *Server) handleAdminSchedulerTick(w http.ResponseWriter, r *http.Request) {
	items, err := s.scheduler.Tick(r.Context(), time.Now().UnixMilli())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"ticked_at":  time.Now().UnixMilli(),
		"dispatched": items,
	})
}

func (s *Server) handleAdminBackupDB(w http.ResponseWriter, r *http.Request) {
	dbPath := s.store.DBPath()
	if dbPath == "" || dbPath == ":memory:" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "当前使用内存数据库，不支持导出文件备份"})
		return
	}
	_ = s.store.CheckpointWAL()
	f, err := os.Open(dbPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="fuck-adhd-backup.db"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (s *Server) handleAdminListSyndications(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.store.ListAllSyndications(limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAdminRetrySyndication(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid syndication id"})
		return
	}
	syn, err := s.store.GetSyndicationByID(id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	memo, err := s.store.GetMemo(syn.MemoID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	results, err := syndication.SyndicateMemo(r.Context(), s.store, memo, []string{syn.Platform})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if len(results) == 0 {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "未生成分发结果"})
		return
	}
	writeJSON(w, http.StatusOK, results[0])
}

func (s *Server) handleAdminVerifySyndication(w http.ResponseWriter, r *http.Request) {
	platform := strings.ToLower(strings.TrimSpace(r.PathValue("platform")))
	if !syndication.ValidPlatforms[platform] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unsupported platform"})
		return
	}
	cfg, err := s.store.GetSyndicationConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	account, err := syndication.VerifyPlatform(r.Context(), cfg, platform)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"platform": platform,
		"account":  account,
	})
}

func (s *Server) handleAdminTestSyndication(w http.ResponseWriter, r *http.Request) {
	platform := strings.ToLower(strings.TrimSpace(r.PathValue("platform")))
	if !syndication.ValidPlatforms[platform] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unsupported platform"})
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	_ = readJSON(r, &body)
	text := strings.TrimSpace(body.Text)
	if text == "" {
		text = "[fuck-adhd] 后台分发连通测试"
	}
	cfg, err := s.store.GetSyndicationConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	status, remoteURL, errMsg := syndication.TestPublishPlatform(r.Context(), cfg, platform, text)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         status == "published" || status == "mock_published" || status == "manual_intent",
		"platform":   platform,
		"status":     status,
		"remote_url": remoteURL,
		"error":      errMsg,
	})
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "API endpoint not found"})
		return
	}

	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean == "" || clean == "." {
		clean = "index.html"
	}

	data, err := fs.ReadFile(s.staticFS, clean)
	if err != nil {
		// SPA fallback to index.html if file not found
		if clean != "index.html" {
			data, err = fs.ReadFile(s.staticFS, "index.html")
			if err == nil {
				clean = "index.html"
			}
		}
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ext := strings.ToLower(path.Ext(clean))
	switch ext {
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
	case ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		if clean == "sw.js" {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Service-Worker-Allowed", "/")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
	case ".json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
