package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/api"
	"github.com/LosLiSang/fuck-adhd/backend/internal/config"
	"github.com/LosLiSang/fuck-adhd/backend/internal/scheduler"
	"github.com/LosLiSang/fuck-adhd/backend/internal/sse"
	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
	"github.com/LosLiSang/fuck-adhd/backend/webdist"
)

func main() {
	cfg := config.Load()

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("[fuck-adhd] failed to open database: %v", err)
	}
	defer st.Close()

	hub := sse.NewHub()
	sched := scheduler.Start(st, hub, cfg.SchedulerIntervalMs, cfg.AppURL, cfg.EnableScheduler)
	defer sched.Stop()

	srv := api.NewServer(cfg, st, hub, sched, webdist.DistFS)
	addr := cfg.Host + ":" + cfg.Port
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[fuck-adhd] Go server listening on http://localhost:%s (bind %s)", cfg.Port, addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[fuck-adhd] listen error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
