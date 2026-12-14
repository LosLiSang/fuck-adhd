package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                string
	Host                string
	DBPath              string
	AuthToken           string
	EnableScheduler     bool
	AppURL              string
	SchedulerIntervalMs int
}

func Load() Config {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "3456"
	}
	host := strings.TrimSpace(os.Getenv("HOST"))
	if host == "" {
		host = "0.0.0.0"
	}
	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = "./data/focus-note.db"
	}
	enableScheduler := strings.ToLower(strings.TrimSpace(os.Getenv("ENABLE_SCHEDULER"))) != "false"
	intervalMs := 10000
	if raw := strings.TrimSpace(os.Getenv("SCHEDULER_INTERVAL_MS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 1000 {
			intervalMs = parsed
		}
	}

	return Config{
		Port:                port,
		Host:                host,
		DBPath:              dbPath,
		AuthToken:           strings.TrimSpace(os.Getenv("AUTH_TOKEN")),
		EnableScheduler:     enableScheduler,
		AppURL:              strings.TrimSpace(os.Getenv("APP_URL")),
		SchedulerIntervalMs: intervalMs,
	}
}
