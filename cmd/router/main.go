package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/fsnotify/fsnotify"
	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/control"
	"github.com/roach/claude-router/internal/logging"
	"github.com/roach/claude-router/internal/proxy"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Ensure log directory exists
	os.MkdirAll("logs", 0755)

	if cfg.Logging.File != "" {
		logFile, err := os.OpenFile(cfg.Logging.File, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			log.Fatalf("failed to open log file %s: %v", cfg.Logging.File, err)
		}
		defer logFile.Close()
		log.SetOutput(logFile)
	}

	stats := logging.NewTokenStats(cfg.Logging.TokenStatsFile)
	stats.Load()

	// Set up HTTP mux
	mux := http.NewServeMux()

	// Proxy handler for /v1/messages (with routing)
	proxyHandler := proxy.NewHandler(cfg, stats)
	mux.Handle("POST /v1/messages", proxyHandler)

	// Pass-through handler for other /v1/* endpoints (organizations, account, etc.)
	passThroughHandler := proxy.NewPassThroughHandler(cfg)
	mux.Handle("/v1/", passThroughHandler)

	// Control API
	api := control.NewAPI(cfg, stats, *configPath)
	api.RegisterRoutes(mux)

	// Config file watcher
	go watchConfig(*configPath, cfg)

	// Periodic stats save
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		stats.Save()
		os.Exit(0)
	}()

	// Wrap mux with logging middleware
	loggedMux := proxy.NewLoggingMiddleware(mux)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("claude-router listening on %s (task: %s)", addr, cfg.GetCurrentTask())
	if err := http.ListenAndServe(addr, loggedMux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func watchConfig(path string, cfg *config.Config) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("config watcher disabled: %v", err)
		return
	}
	defer watcher.Close()

	watcher.Add(path)
	for {
		select {
		case event := <-watcher.Events:
			if event.Op&fsnotify.Write == fsnotify.Write {
				newCfg, err := config.Load(path)
				if err != nil {
					log.Printf("config reload failed: %v", err)
					continue
				}
				*cfg = *newCfg
				log.Printf("config reloaded (task: %s)", cfg.GetCurrentTask())
			}
		case err := <-watcher.Errors:
			log.Printf("config watcher error: %v", err)
		}
	}
}
