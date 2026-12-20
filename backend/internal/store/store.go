package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
)

type Memo struct {
	ID           int64        `json:"id"`
	Content      string       `json:"content"`
	CreatedAt    int64        `json:"created_at"`
	UpdatedAt    int64        `json:"updated_at"`
	Syndications []Syndication `json:"syndications"`
}

type Syndication struct {
	ID        int64  `json:"id"`
	MemoID    int64  `json:"memo_id"`
	Platform  string `json:"platform"`
	Status    string `json:"status"`
	RemoteURL string `json:"remote_url"`
	Error     string `json:"error"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

type Todo struct {
	ID                int64  `json:"id"`
	Title             string `json:"title"`
	Status            string `json:"status"`
	RemindIntervalMin int    `json:"remind_interval_min"`
	BackoffEnabled    bool   `json:"backoff_enabled"`
	IsImportant       bool   `json:"is_important"`
	IsUrgent          bool   `json:"is_urgent"`
	DueAt             *int64 `json:"due_at"`
	RemindCount       int    `json:"remind_count"`
	Round             int    `json:"round"`
	StageNote         string `json:"stage_note"`
	NextRemindAt      *int64 `json:"next_remind_at"`
	LastRemindedAt    *int64 `json:"last_reminded_at"`
	CreatedAt         int64  `json:"created_at"`
	CompletedAt       *int64 `json:"completed_at"`
}

func QuadrantOf(isImportant, isUrgent bool) string {
	switch {
	case isImportant && isUrgent:
		return "q1"
	case isImportant && !isUrgent:
		return "q2"
	case !isImportant && isUrgent:
		return "q3"
	default:
		return "q4"
	}
}

func (t Todo) Quadrant() string {
	return QuadrantOf(t.IsImportant, t.IsUrgent)
}

type PushLog struct {
	ID        int64  `json:"id"`
	TodoID    *int64 `json:"todo_id"`
	Channel   string `json:"channel"`
	Ok        int    `json:"ok"`
	Detail    string `json:"detail"`
	CreatedAt int64  `json:"created_at"`
}

type NtfyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Token   string `json:"token"`
}

type GotifyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Token   string `json:"token"`
}

type WebhookURLConfig struct {
	Enabled    bool   `json:"enabled"`
	WebhookURL string `json:"webhookUrl"`
}

type GenericWebhookConfig struct {
	Enabled     bool   `json:"enabled"`
	URL         string `json:"url"`
	HeadersJson string `json:"headersJson"`
}

type WecomConfig struct {
	Enabled          bool   `json:"enabled"`
	WebhookURL       string `json:"webhookUrl"`
	MentionedMobiles string `json:"mentionedMobiles"`
}

type DingtalkConfig struct {
	Enabled         bool   `json:"enabled"`
	WebhookURL      string `json:"webhookUrl"`
	Secret          string `json:"secret"`
	AtMobiles       string `json:"atMobiles"`
	AtAll           bool   `json:"atAll"`
	BombBurst       int    `json:"bombBurst"`
	BombIntervalSec int    `json:"bombIntervalSec"`
}

type WechatConfig struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
	Token    string `json:"token"`
	UID      string `json:"uid"`
	APIBase  string `json:"apiBase"`
}

type EmailConfig struct {
	Enabled         bool   `json:"enabled"`
	SMTPHost        string `json:"smtpHost"`
	SMTPPort        int    `json:"smtpPort"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	From            string `json:"from"`
	To              string `json:"to"`
	UseTLS          bool   `json:"useTls"`
	BombBurst       int    `json:"bombBurst"`
	BombIntervalSec int    `json:"bombIntervalSec"`
}

type EscalationConfig struct {
	Enabled             bool   `json:"enabled"`
	EmailBombStartLevel int    `json:"emailBombStartLevel"`
	EmailBombBurst      int    `json:"emailBombBurst"`
	AccelerateOnIgnore  bool   `json:"accelerateOnIgnore"`
	QuietStart          string `json:"quietStart"`
	QuietEnd            string `json:"quietEnd"`
	QuietBypassQ1       bool   `json:"quietBypassQ1"`
}

type ChannelsConfig struct {
	Ntfy       NtfyConfig           `json:"ntfy"`
	Gotify     GotifyConfig         `json:"gotify"`
	Feishu     WebhookURLConfig     `json:"feishu"`
	Wecom      WecomConfig          `json:"wecom"`
	Dingtalk   DingtalkConfig       `json:"dingtalk"`
	Wechat     WechatConfig         `json:"wechat"`
	Email      EmailConfig          `json:"email"`
	Escalation EscalationConfig     `json:"escalation"`
	Webhook    GenericWebhookConfig `json:"webhook"`
}

func DefaultChannelsConfig() ChannelsConfig {
	return ChannelsConfig{
		Dingtalk: DingtalkConfig{BombBurst: 3, BombIntervalSec: 2},
		Wechat:   WechatConfig{Provider: "serverchan"},
		Email:    EmailConfig{SMTPPort: 465, UseTLS: true, BombBurst: 3, BombIntervalSec: 2},
		Escalation: EscalationConfig{
			Enabled:             true,
			EmailBombStartLevel: 1,
			EmailBombBurst:      3,
			QuietBypassQ1:       true,
		},
	}
}

type XSyndicationConfig struct {
	Enabled      bool   `json:"enabled"`
	DryRun       bool   `json:"dryRun"`
	BridgeURL    string `json:"bridgeUrl"`
	Token        string `json:"token"`
	Cookie       string `json:"cookie"`
	AuthToken    string `json:"authToken"`
	Ct0          string `json:"ct0"`
	APIKey       string `json:"apiKey"`
	APISecret    string `json:"apiSecret"`
	AccessToken  string `json:"accessToken"`
	AccessSecret string `json:"accessSecret"`
	ProxyURL     string `json:"proxyUrl"`
}

type BilibiliSyndicationConfig struct {
	Enabled   bool   `json:"enabled"`
	DryRun    bool   `json:"dryRun"`
	BridgeURL string `json:"bridgeUrl"`
	Token     string `json:"token"`
	Cookie    string `json:"cookie"`
	Sessdata  string `json:"sessdata"`
	BiliJct   string `json:"biliJct"`
}

type NeteaseSyndicationConfig struct {
	Enabled   bool   `json:"enabled"`
	DryRun    bool   `json:"dryRun"`
	BridgeURL string `json:"bridgeUrl"`
	Token     string `json:"token"`
	Cookie    string `json:"cookie"`
	MusicU    string `json:"musicU"`
	CSRF      string `json:"csrf"`
}

type SyndicationConfig struct {
	X        XSyndicationConfig        `json:"x"`
	Bilibili BilibiliSyndicationConfig `json:"bilibili"`
	Netease  NeteaseSyndicationConfig  `json:"netease"`
}

func DefaultSyndicationConfig() SyndicationConfig {
	return SyndicationConfig{
		X:        XSyndicationConfig{DryRun: true},
		Bilibili: BilibiliSyndicationConfig{DryRun: true},
		Netease:  NeteaseSyndicationConfig{DryRun: true},
	}
}

type Store struct {
	db     *sql.DB
	dbPath string
}

func Open(dbPath string) (*Store, error) {
	if dbPath == "" {
		dbPath = "./data/fuck-adhd.db"
	}
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Keep single writer/connection for modernc sqlite stability with WAL & BEGIN IMMEDIATE
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec pragma %q: %w", p, err)
		}
	}

	schema := `
	CREATE TABLE IF NOT EXISTS memos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		content TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS todos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'open',
		remind_interval_min INTEGER NOT NULL DEFAULT 0,
		backoff_enabled INTEGER NOT NULL DEFAULT 0,
		is_important INTEGER NOT NULL DEFAULT 0,
		is_urgent INTEGER NOT NULL DEFAULT 1,
		due_at INTEGER,
		remind_count INTEGER NOT NULL DEFAULT 0,
		round INTEGER NOT NULL DEFAULT 1,
		stage_note TEXT NOT NULL DEFAULT '',
		next_remind_at INTEGER,
		last_reminded_at INTEGER,
		created_at INTEGER NOT NULL,
		completed_at INTEGER
	);

	CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS push_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		todo_id INTEGER,
		channel TEXT NOT NULL,
		ok INTEGER NOT NULL,
		detail TEXT,
		created_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS syndications (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		memo_id INTEGER NOT NULL REFERENCES memos(id) ON DELETE CASCADE,
		platform TEXT NOT NULL,
		status TEXT NOT NULL,
		remote_url TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		UNIQUE(memo_id, platform)
	);

	CREATE INDEX IF NOT EXISTS idx_todos_status_remind ON todos (status, next_remind_at);
	CREATE INDEX IF NOT EXISTS idx_memos_created_at ON memos (created_at DESC);
	CREATE INDEX IF NOT EXISTS idx_push_logs_created_at ON push_logs (created_at DESC);
	CREATE INDEX IF NOT EXISTS idx_syndications_memo_id ON syndications (memo_id);
	`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN remind_count INTEGER NOT NULL DEFAULT 0;`)
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN round INTEGER NOT NULL DEFAULT 1;`)
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN stage_note TEXT NOT NULL DEFAULT '';`)
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN backoff_enabled INTEGER NOT NULL DEFAULT 0;`)
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN is_important INTEGER NOT NULL DEFAULT 0;`)
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN is_urgent INTEGER NOT NULL DEFAULT 1;`)
	_, _ = db.Exec(`ALTER TABLE todos ADD COLUMN due_at INTEGER;`)

	return &Store{db: db, dbPath: dbPath}, nil
}

func (s *Store) DBPath() string {
	return s.dbPath
}

func (s *Store) CheckpointWAL() error {
	_, err := s.db.Exec("PRAGMA wal_checkpoint(PASSIVE);")
	return err
}

func (s *Store) Close() error {
	return s.db.Close()
}

func nowMs() int64 {
	return time.Now().UnixMilli()
}

func (s *Store) listSyndicationsByMemoIDs(memoIDs []int64) (map[int64][]Syndication, error) {
	result := make(map[int64][]Syndication)
	if len(memoIDs) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(memoIDs))
	args := make([]any, len(memoIDs))
	for i, id := range memoIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf(
		`SELECT id, memo_id, platform, status, remote_url, error, created_at, updated_at
		 FROM syndications WHERE memo_id IN (%s) ORDER BY id ASC`,
		strings.Join(placeholders, ","),
	)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var syn Syndication
		if err := rows.Scan(
			&syn.ID, &syn.MemoID, &syn.Platform, &syn.Status,
			&syn.RemoteURL, &syn.Error, &syn.CreatedAt, &syn.UpdatedAt,
		); err != nil {
			return nil, err
		}
		result[syn.MemoID] = append(result[syn.MemoID], syn)
	}
	return result, rows.Err()
}

func (s *Store) ListMemos(q string, limit int) ([]Memo, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	trimmed := strings.TrimSpace(q)

	var rows *sql.Rows
	var err error
	if trimmed != "" {
		rows, err = s.db.Query(
			`SELECT id, content, created_at, updated_at FROM memos
			 WHERE content LIKE ? ORDER BY created_at DESC, id DESC LIMIT ?`,
			"%"+trimmed+"%", limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, content, created_at, updated_at FROM memos
			 ORDER BY created_at DESC, id DESC LIMIT ?`,
			limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	memos := make([]Memo, 0)
	ids := make([]int64, 0)
	for rows.Next() {
		var m Memo
		if err := rows.Scan(&m.ID, &m.Content, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Syndications = []Syndication{}
		memos = append(memos, m)
		ids = append(ids, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	synMap, err := s.listSyndicationsByMemoIDs(ids)
	if err != nil {
		return nil, err
	}
	for i := range memos {
		if list, ok := synMap[memos[i].ID]; ok {
			memos[i].Syndications = list
		}
	}
	return memos, nil
}

func (s *Store) GetMemo(id int64) (*Memo, error) {
	var m Memo
	err := s.db.QueryRow(
		`SELECT id, content, created_at, updated_at FROM memos WHERE id = ?`,
		id,
	).Scan(&m.ID, &m.Content, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.Syndications = []Syndication{}
	synMap, err := s.listSyndicationsByMemoIDs([]int64{m.ID})
	if err != nil {
		return nil, err
	}
	if list, ok := synMap[m.ID]; ok {
		m.Syndications = list
	}
	return &m, nil
}

func (s *Store) CreateMemo(content string) (*Memo, error) {
	text := strings.TrimSpace(content)
	if text == "" {
		return nil, fmt.Errorf("%w: memo content is required", ErrInvalid)
	}
	now := nowMs()
	res, err := s.db.Exec(
		`INSERT INTO memos (content, created_at, updated_at) VALUES (?, ?, ?)`,
		text, now, now,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetMemo(id)
}

func (s *Store) UpdateMemo(id int64, content string) (*Memo, error) {
	text := strings.TrimSpace(content)
	if text == "" {
		return nil, fmt.Errorf("%w: memo content is required", ErrInvalid)
	}
	now := nowMs()
	res, err := s.db.Exec(
		`UPDATE memos SET content = ?, updated_at = ? WHERE id = ?`,
		text, now, id,
	)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, ErrNotFound
	}
	return s.GetMemo(id)
}

func (s *Store) DeleteMemo(id int64) error {
	res, err := s.db.Exec(`DELETE FROM memos WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ExportMemosMarkdown() (string, error) {
	memos, err := s.ListMemos("", 500)
	if err != nil {
		return "", err
	}
	if len(memos) == 0 {
		return "# fuck-adhd 随手记\n\n_暂无记录_\n", nil
	}
	var b strings.Builder
	b.WriteString("# fuck-adhd 随手记\n\n")
	currentDay := ""
	for _, m := range memos {
		t := time.UnixMilli(m.CreatedAt).Local()
		day := t.Format("2006-01-02")
		hm := t.Format("15:04")
		if day != currentDay {
			currentDay = day
			b.WriteString("## " + day + "\n\n")
		}
		b.WriteString("### " + hm + "\n\n" + m.Content + "\n\n")
	}
	return b.String(), nil
}

func (s *Store) UpsertSyndication(memoID int64, platform, status, remoteURL, errMsg string) (*Syndication, error) {
	now := nowMs()
	_, err := s.db.Exec(`
		INSERT INTO syndications (memo_id, platform, status, remote_url, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(memo_id, platform) DO UPDATE SET
			status = excluded.status,
			remote_url = excluded.remote_url,
			error = excluded.error,
			updated_at = excluded.updated_at
	`, memoID, platform, status, remoteURL, errMsg, now, now)
	if err != nil {
		return nil, err
	}
	var syn Syndication
	err = s.db.QueryRow(`
		SELECT id, memo_id, platform, status, remote_url, error, created_at, updated_at
		FROM syndications WHERE memo_id = ? AND platform = ?
	`, memoID, platform).Scan(
		&syn.ID, &syn.MemoID, &syn.Platform, &syn.Status,
		&syn.RemoteURL, &syn.Error, &syn.CreatedAt, &syn.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &syn, nil
}

func scanTodo(scanner interface{ Scan(dest ...any) error }) (*Todo, error) {
	var t Todo
	var backoffInt, importantInt, urgentInt int
	var dueAt, nextRemind, lastReminded, completedAt sql.NullInt64
	if err := scanner.Scan(
		&t.ID, &t.Title, &t.Status, &t.RemindIntervalMin, &backoffInt,
		&importantInt, &urgentInt, &dueAt, &t.RemindCount,
		&t.Round, &t.StageNote, &nextRemind, &lastReminded, &t.CreatedAt, &completedAt,
	); err != nil {
		return nil, err
	}
	t.BackoffEnabled = backoffInt != 0
	t.IsImportant = importantInt != 0
	t.IsUrgent = urgentInt != 0
	if dueAt.Valid {
		v := dueAt.Int64
		t.DueAt = &v
	}
	if t.Round < 1 {
		t.Round = 1
	}
	if nextRemind.Valid {
		v := nextRemind.Int64
		t.NextRemindAt = &v
	}
	if lastReminded.Valid {
		v := lastReminded.Int64
		t.LastRemindedAt = &v
	}
	if completedAt.Valid {
		v := completedAt.Int64
		t.CompletedAt = &v
	}
	return &t, nil
}

func (s *Store) ListTodos(includeDone bool) ([]Todo, error) {
	query := `SELECT id, title, status, remind_interval_min, COALESCE(backoff_enabled, 0), COALESCE(is_important, 0), COALESCE(is_urgent, 1), due_at, COALESCE(remind_count, 0), COALESCE(round, 1), COALESCE(stage_note, ''), next_remind_at, last_reminded_at, created_at, completed_at
		FROM todos WHERE status = 'open'
		ORDER BY CASE
			WHEN COALESCE(is_important, 0) = 1 AND COALESCE(is_urgent, 1) = 1 THEN 1
			WHEN COALESCE(is_important, 0) = 1 AND COALESCE(is_urgent, 1) = 0 THEN 2
			WHEN COALESCE(is_important, 0) = 0 AND COALESCE(is_urgent, 1) = 1 THEN 3
			ELSE 4
		END ASC,
		CASE WHEN due_at IS NULL THEN 1 ELSE 0 END ASC, due_at ASC,
		CASE WHEN next_remind_at IS NULL THEN 1 ELSE 0 END ASC, next_remind_at ASC, id DESC`
	if includeDone {
		query = `SELECT id, title, status, remind_interval_min, COALESCE(backoff_enabled, 0), COALESCE(is_important, 0), COALESCE(is_urgent, 1), due_at, COALESCE(remind_count, 0), COALESCE(round, 1), COALESCE(stage_note, ''), next_remind_at, last_reminded_at, created_at, completed_at
			FROM todos
			ORDER BY CASE WHEN status = 'open' THEN 0 ELSE 1 END ASC,
			         CASE
			             WHEN status = 'open' AND COALESCE(is_important, 0) = 1 AND COALESCE(is_urgent, 1) = 1 THEN 1
			             WHEN status = 'open' AND COALESCE(is_important, 0) = 1 AND COALESCE(is_urgent, 1) = 0 THEN 2
			             WHEN status = 'open' AND COALESCE(is_important, 0) = 0 AND COALESCE(is_urgent, 1) = 1 THEN 3
			             ELSE 4
			         END ASC,
			         CASE WHEN due_at IS NULL THEN 1 ELSE 0 END ASC, due_at ASC,
			         CASE WHEN next_remind_at IS NULL THEN 1 ELSE 0 END ASC,
			         next_remind_at ASC,
			         completed_at DESC,
			         id DESC`
	}
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Todo, 0)
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) GetTodo(id int64) (*Todo, error) {
	row := s.db.QueryRow(
		`SELECT id, title, status, remind_interval_min, COALESCE(backoff_enabled, 0), COALESCE(is_important, 0), COALESCE(is_urgent, 1), due_at, COALESCE(remind_count, 0), COALESCE(round, 1), COALESCE(stage_note, ''), next_remind_at, last_reminded_at, created_at, completed_at
		 FROM todos WHERE id = ?`,
		id,
	)
	t, err := scanTodo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

func (s *Store) CreateTodo(title string, remindIntervalMin int, nextRemindAt *int64) (*Todo, error) {
	return s.CreateTodoWithBackoff(title, remindIntervalMin, false, nextRemindAt)
}

func (s *Store) CreateTodoWithBackoff(title string, remindIntervalMin int, backoffEnabled bool, nextRemindAt *int64) (*Todo, error) {
	return s.CreateTodoWithPriority(title, remindIntervalMin, backoffEnabled, false, true, nextRemindAt)
}

func (s *Store) CreateTodoWithPriority(title string, remindIntervalMin int, backoffEnabled bool, isImportant bool, isUrgent bool, nextRemindAt *int64) (*Todo, error) {
	return s.CreateTodoFull(title, remindIntervalMin, backoffEnabled, isImportant, isUrgent, nil, nextRemindAt)
}

func (s *Store) CreateTodoFull(title string, remindIntervalMin int, backoffEnabled bool, isImportant bool, isUrgent bool, dueAt *int64, nextRemindAt *int64) (*Todo, error) {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		return nil, fmt.Errorf("%w: todo title is required", ErrInvalid)
	}
	if remindIntervalMin < 0 {
		remindIntervalMin = 0
	}
	if dueAt != nil && *dueAt > 0 {
		isUrgent = true
	}
	if isImportant && isUrgent {
		backoffEnabled = false
	}
	now := nowMs()
	var dueArg any
	if dueAt != nil && *dueAt > 0 {
		dueArg = *dueAt
	}
	var nextVal any
	if nextRemindAt != nil {
		nextVal = *nextRemindAt
	} else if remindIntervalMin > 0 {
		nextVal = now + int64(remindIntervalMin)*60000
	}
	backoffInt := 0
	if backoffEnabled {
		backoffInt = 1
	}
	importantInt := 0
	if isImportant {
		importantInt = 1
	}
	urgentInt := 0
	if isUrgent {
		urgentInt = 1
	}

	res, err := s.db.Exec(
		`INSERT INTO todos (title, status, remind_interval_min, backoff_enabled, is_important, is_urgent, due_at, next_remind_at, last_reminded_at, created_at, completed_at)
		 VALUES (?, 'open', ?, ?, ?, ?, ?, ?, NULL, ?, NULL)`,
		cleanTitle, remindIntervalMin, backoffInt, importantInt, urgentInt, dueArg, nextVal, now,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetTodo(id)
}

func (s *Store) UpdateTodo(id int64, title *string, remindIntervalMin *int, backoffEnabled *bool, nextRemindAt *int64) (*Todo, error) {
	return s.UpdateTodoWithPriority(id, title, remindIntervalMin, backoffEnabled, nil, nil, nextRemindAt)
}

func (s *Store) UpdateTodoWithPriority(id int64, title *string, remindIntervalMin *int, backoffEnabled *bool, isImportant *bool, isUrgent *bool, nextRemindAt *int64) (*Todo, error) {
	return s.UpdateTodoFull(id, title, remindIntervalMin, backoffEnabled, isImportant, isUrgent, nil, false, nextRemindAt)
}

func (s *Store) UpdateTodoFull(id int64, title *string, remindIntervalMin *int, backoffEnabled *bool, isImportant *bool, isUrgent *bool, dueAt *int64, clearDueAt bool, nextRemindAt *int64) (*Todo, error) {
	existing, err := s.GetTodo(id)
	if err != nil {
		return nil, err
	}
	newTitle := existing.Title
	if title != nil {
		trimmed := strings.TrimSpace(*title)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: todo title cannot be empty", ErrInvalid)
		}
		newTitle = trimmed
	}
	newInterval := existing.RemindIntervalMin
	if remindIntervalMin != nil {
		if *remindIntervalMin < 0 {
			newInterval = 0
		} else {
			newInterval = *remindIntervalMin
		}
	}
	newImportant := existing.IsImportant
	if isImportant != nil {
		newImportant = *isImportant
	}
	newUrgent := existing.IsUrgent
	if isUrgent != nil {
		newUrgent = *isUrgent
	}
	newDue := existing.DueAt
	if clearDueAt {
		newDue = nil
	} else if dueAt != nil {
		if *dueAt > 0 {
			v := *dueAt
			newDue = &v
		} else {
			newDue = nil
		}
	}
	if newDue != nil && *newDue > 0 {
		newUrgent = true
	}
	oldQuad := existing.Quadrant()
	newQuad := QuadrantOf(newImportant, newUrgent)

	newBackoff := existing.BackoffEnabled
	if oldQuad != newQuad {
		if remindIntervalMin == nil {
			switch newQuad {
			case "q1":
				newInterval = 15
			case "q2":
				newInterval = 360
			case "q3":
				newInterval = 60
			default:
				newInterval = 4320
			}
		}
		if backoffEnabled == nil {
			newBackoff = newQuad == "q4"
		}
	}
	if backoffEnabled != nil {
		newBackoff = *backoffEnabled
	}
	if newImportant && newUrgent {
		newBackoff = false
	}
	backoffInt := 0
	if newBackoff {
		backoffInt = 1
	}
	importantInt := 0
	if newImportant {
		importantInt = 1
	}
	urgentInt := 0
	if newUrgent {
		urgentInt = 1
	}

	newNext := existing.NextRemindAt
	newCount := existing.RemindCount
	now := nowMs()
	if nextRemindAt != nil {
		v := *nextRemindAt
		newNext = &v
	} else if remindIntervalMin != nil {
		newCount = 0
		if newInterval > 0 && existing.Status == "open" {
			v := now + int64(newInterval)*60000
			newNext = &v
		} else {
			newNext = nil
		}
	} else if oldQuad != newQuad && existing.Status == "open" {
		if existing.NextRemindAt == nil || *existing.NextRemindAt > now {
			if newInterval > 0 {
				v := now + int64(newInterval)*60000
				newNext = &v
			} else {
				newNext = nil
			}
		}
	}

	var dueArg any
	if newDue != nil && *newDue > 0 {
		dueArg = *newDue
	}
	var nextArg any
	if newNext != nil {
		nextArg = *newNext
	}
	if _, err := s.db.Exec(
		`UPDATE todos SET title = ?, remind_interval_min = ?, backoff_enabled = ?, is_important = ?, is_urgent = ?, due_at = ?, remind_count = ?, next_remind_at = ? WHERE id = ?`,
		newTitle, newInterval, backoffInt, importantInt, urgentInt, dueArg, newCount, nextArg, id,
	); err != nil {
		return nil, err
	}
	return s.GetTodo(id)
}

func (s *Store) CompleteTodo(id int64) (*Todo, error) {
	now := nowMs()
	res, err := s.db.Exec(
		`UPDATE todos SET status = 'done', completed_at = ?, next_remind_at = NULL, remind_count = 0 WHERE id = ?`,
		now, id,
	)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, ErrNotFound
	}
	return s.GetTodo(id)
}

func (s *Store) ReopenTodo(id int64) (*Todo, error) {
	existing, err := s.GetTodo(id)
	if err != nil {
		return nil, err
	}
	var nextArg any
	if existing.RemindIntervalMin > 0 {
		nextArg = nowMs() + int64(existing.RemindIntervalMin)*60000
	}
	if _, err := s.db.Exec(
		`UPDATE todos SET status = 'open', completed_at = NULL, next_remind_at = ?, remind_count = 0 WHERE id = ?`,
		nextArg, id,
	); err != nil {
		return nil, err
	}
	return s.GetTodo(id)
}

func (s *Store) SnoozeTodo(id int64, minutes int) (*Todo, error) {
	if _, err := s.GetTodo(id); err != nil {
		return nil, err
	}
	if minutes <= 0 {
		minutes = 15
	}
	nextAt := nowMs() + int64(minutes)*60000
	if _, err := s.db.Exec(
		`UPDATE todos SET status = 'open', completed_at = NULL, next_remind_at = ?, remind_count = 0 WHERE id = ?`,
		nextAt, id,
	); err != nil {
		return nil, err
	}
	return s.GetTodo(id)
}

// NextRoundTodo marks the current stage handled, records an optional progress note,
// advances round = round + 1, resets remind_count, and schedules next_remind_at after afterMinutes.
func (s *Store) NextRoundTodo(id int64, note string, afterMinutes int) (*Todo, error) {
	if _, err := s.GetTodo(id); err != nil {
		return nil, err
	}
	if afterMinutes <= 0 {
		afterMinutes = 120
	}
	if afterMinutes > 525600 {
		afterMinutes = 525600
	}
	nextAt := nowMs() + int64(afterMinutes)*60000
	cleanNote := strings.TrimSpace(note)
	if _, err := s.db.Exec(
		`UPDATE todos
		 SET status = 'open',
		     completed_at = NULL,
		     round = COALESCE(round, 1) + 1,
		     stage_note = ?,
		     remind_count = 0,
		     next_remind_at = ?
		 WHERE id = ?`,
		cleanNote, nextAt, id,
	); err != nil {
		return nil, err
	}
	return s.GetTodo(id)
}

func (s *Store) DeleteTodo(id int64) error {
	res, err := s.db.Exec(`DELETE FROM todos WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ClaimDueTodos atomically selects due open TODOs inside BEGIN IMMEDIATE and advances next_remind_at
// so a reminder never double-fires across ticks or nodes.
func (s *Store) ClaimDueTodos(now int64) ([]Todo, error) {
	return s.ClaimDueTodosWithOptions(now, false)
}

func (s *Store) ClaimDueTodosWithOptions(now int64, accelerateOnIgnore bool) ([]Todo, error) {
	if _, err := s.db.Exec(`BEGIN IMMEDIATE`); err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = s.db.Exec(`ROLLBACK`)
		}
	}()

	rows, err := s.db.Query(
		`SELECT id, title, status, remind_interval_min, COALESCE(backoff_enabled, 0), COALESCE(is_important, 0), COALESCE(is_urgent, 1), due_at, COALESCE(remind_count, 0), COALESCE(round, 1), COALESCE(stage_note, ''), next_remind_at, last_reminded_at, created_at, completed_at
		 FROM todos
		 WHERE status = 'open' AND next_remind_at IS NOT NULL AND next_remind_at <= ?
		 ORDER BY next_remind_at ASC, id ASC`,
		now,
	)
	if err != nil {
		return nil, err
	}

	due := make([]Todo, 0)
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		due = append(due, *t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	for i := range due {
		newCount := due[i].RemindCount + 1
		var nextPtr *int64
		var nextArg any
		if due[i].RemindIntervalMin > 0 {
			effectiveInterval := due[i].RemindIntervalMin
			isQ1 := due[i].IsImportant && due[i].IsUrgent
			if !isQ1 && due[i].BackoffEnabled {
				shift := newCount
				if shift > 10 {
					shift = 10
				}
				maxInterval := 7 * 1440
				if effectiveInterval > maxInterval {
					maxInterval = effectiveInterval
				}
				scaled := int64(effectiveInterval) << shift
				if scaled <= 0 || scaled > int64(maxInterval) {
					effectiveInterval = maxInterval
				} else {
					effectiveInterval = int(scaled)
				}
			} else if isQ1 && accelerateOnIgnore && newCount >= 3 && effectiveInterval > 5 {
				effectiveInterval = effectiveInterval / 2
				if effectiveInterval < 5 {
					effectiveInterval = 5
				}
			}
			v := now + int64(effectiveInterval)*60000
			nextPtr = &v
			nextArg = v
		}
		if _, err := s.db.Exec(
			`UPDATE todos SET last_reminded_at = ?, next_remind_at = ?, remind_count = ? WHERE id = ?`,
			now, nextArg, newCount, due[i].ID,
		); err != nil {
			return nil, err
		}
		last := now
		due[i].LastRemindedAt = &last
		due[i].NextRemindAt = nextPtr
		due[i].RemindCount = newCount
	}

	if _, err := s.db.Exec(`COMMIT`); err != nil {
		return nil, err
	}
	committed = true
	return due, nil
}

func (s *Store) GetChannelsConfig() (ChannelsConfig, error) {
	cfg := DefaultChannelsConfig()
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'channels_config'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	if cfg.Dingtalk.BombBurst <= 0 {
		cfg.Dingtalk.BombBurst = 3
	}
	if cfg.Dingtalk.BombIntervalSec <= 0 {
		cfg.Dingtalk.BombIntervalSec = 2
	}
	if cfg.Email.SMTPPort <= 0 {
		cfg.Email.SMTPPort = 465
	}
	if cfg.Email.BombBurst <= 0 {
		cfg.Email.BombBurst = 3
	}
	if cfg.Email.BombIntervalSec <= 0 {
		cfg.Email.BombIntervalSec = 2
	}
	if cfg.Wechat.Provider == "" {
		cfg.Wechat.Provider = "serverchan"
	}
	if cfg.Escalation.EmailBombStartLevel <= 0 {
		cfg.Escalation.EmailBombStartLevel = 1
	}
	if cfg.Escalation.EmailBombBurst <= 0 {
		cfg.Escalation.EmailBombBurst = 3
	}
	return cfg, nil
}

func (s *Store) SaveChannelsConfig(cfg ChannelsConfig) (ChannelsConfig, error) {
	b, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	_, err = s.db.Exec(`
		INSERT INTO settings (key, value) VALUES ('channels_config', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, string(b))
	return cfg, err
}

func (s *Store) GetSyndicationConfig() (SyndicationConfig, error) {
	cfg := DefaultSyndicationConfig()
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'syndication_config'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg, nil
}

func (s *Store) SaveSyndicationConfig(cfg SyndicationConfig) (SyndicationConfig, error) {
	b, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	_, err = s.db.Exec(`
		INSERT INTO settings (key, value) VALUES ('syndication_config', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, string(b))
	return cfg, err
}

func (s *Store) AddPushLog(todoID *int64, channel string, ok bool, detail string) (PushLog, error) {
	now := nowMs()
	if len(detail) > 500 {
		detail = detail[:500]
	}
	okInt := 0
	if ok {
		okInt = 1
	}
	var todoArg any
	if todoID != nil {
		todoArg = *todoID
	}
	res, err := s.db.Exec(
		`INSERT INTO push_logs (todo_id, channel, ok, detail, created_at) VALUES (?, ?, ?, ?, ?)`,
		todoArg, channel, okInt, detail, now,
	)
	if err != nil {
		return PushLog{}, err
	}
	id, _ := res.LastInsertId()
	return PushLog{
		ID:        id,
		TodoID:    todoID,
		Channel:   channel,
		Ok:        okInt,
		Detail:    detail,
		CreatedAt: now,
	}, nil
}

func (s *Store) ListPushLogs(limit int) ([]PushLog, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.db.Query(
		`SELECT id, todo_id, channel, ok, COALESCE(detail, ''), created_at
		 FROM push_logs ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PushLog, 0)
	for rows.Next() {
		var l PushLog
		var todoID sql.NullInt64
		if err := rows.Scan(&l.ID, &todoID, &l.Channel, &l.Ok, &l.Detail, &l.CreatedAt); err != nil {
			return nil, err
		}
		if todoID.Valid {
			v := todoID.Int64
			l.TodoID = &v
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

type AdminStats struct {
	MemosCount        int `json:"memos_count"`
	TodosOpenCount    int `json:"todos_open_count"`
	TodosDoneCount    int `json:"todos_done_count"`
	SyndicationsCount int `json:"syndications_count"`
	SyndicationsFail  int `json:"syndications_fail_count"`
	PushLogsCount     int `json:"push_logs_count"`
	PushLogsFailCount int `json:"push_logs_fail_count"`
}

func (s *Store) CountStats() (AdminStats, error) {
	var st AdminStats
	queries := []struct {
		sql  string
		dest *int
	}{
		{"SELECT COUNT(*) FROM memos", &st.MemosCount},
		{"SELECT COUNT(*) FROM todos WHERE status = 'open'", &st.TodosOpenCount},
		{"SELECT COUNT(*) FROM todos WHERE status = 'done'", &st.TodosDoneCount},
		{"SELECT COUNT(*) FROM syndications", &st.SyndicationsCount},
		{"SELECT COUNT(*) FROM syndications WHERE status = 'failed'", &st.SyndicationsFail},
		{"SELECT COUNT(*) FROM push_logs", &st.PushLogsCount},
		{"SELECT COUNT(*) FROM push_logs WHERE ok = 0", &st.PushLogsFailCount},
	}
	for _, q := range queries {
		if err := s.db.QueryRow(q.sql).Scan(q.dest); err != nil {
			return st, err
		}
	}
	return st, nil
}

type SyndicationWithMemo struct {
	Syndication
	MemoContent string `json:"memo_content"`
}

func (s *Store) ListAllSyndications(limit int) ([]SyndicationWithMemo, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.db.Query(`
		SELECT s.id, s.memo_id, s.platform, s.status, s.remote_url, s.error, s.created_at, s.updated_at,
		       COALESCE(m.content, '')
		FROM syndications s
		LEFT JOIN memos m ON m.id = s.memo_id
		ORDER BY s.updated_at DESC, s.id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SyndicationWithMemo, 0)
	for rows.Next() {
		var item SyndicationWithMemo
		if err := rows.Scan(
			&item.ID, &item.MemoID, &item.Platform, &item.Status,
			&item.RemoteURL, &item.Error, &item.CreatedAt, &item.UpdatedAt,
			&item.MemoContent,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetSyndicationByID(id int64) (*Syndication, error) {
	var syn Syndication
	err := s.db.QueryRow(`
		SELECT id, memo_id, platform, status, remote_url, error, created_at, updated_at
		FROM syndications WHERE id = ?
	`, id).Scan(
		&syn.ID, &syn.MemoID, &syn.Platform, &syn.Status,
		&syn.RemoteURL, &syn.Error, &syn.CreatedAt, &syn.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &syn, nil
}
