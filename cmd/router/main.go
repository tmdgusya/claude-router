package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/fsnotify/fsnotify"
	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/control"
	"github.com/roach/claude-router/internal/proxy"
	"github.com/roach/claude-router/internal/storage"
)

//go:embed all:static
var staticFS embed.FS

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	os.MkdirAll("logs", 0755)

	if cfg.Logging.File != "" {
		logFile, err := os.OpenFile(cfg.Logging.File, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			log.Fatalf("failed to open log file %s: %v", cfg.Logging.File, err)
		}
		defer logFile.Close()
		log.SetOutput(logFile)
	}

	store, err := storage.NewSQLiteStore(cfg.Logging.TokenStatsDB)
	if err != nil {
		log.Fatalf("failed to open stats db: %v", err)
	}
	defer store.Close()

	mux := http.NewServeMux()

	proxyHandler := proxy.NewHandler(cfg, store)
	mux.Handle("POST /v1/messages", proxyHandler)

	passThroughHandler := proxy.NewPassThroughHandler(cfg)
	mux.Handle("/v1/", passThroughHandler)

	api := control.NewAPI(cfg, store, *configPath)
	api.RegisterRoutes(mux)

	dashAPI := control.NewDashboardAPI(store)
	dashAPI.RegisterDashboardRoutes(mux)

	serveDashboard(mux)

	go watchConfig(*configPath, cfg)

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		store.Close()
		os.Exit(0)
	}()

	loggedMux := proxy.NewLoggingMiddleware(mux)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("claude-router listening on %s (task: %s)", addr, cfg.GetCurrentTask())
	if err := http.ListenAndServe(addr, loggedMux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func serveDashboard(mux *http.ServeMux) {
	distFS, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatalf("failed to create sub filesystem: %v", err)
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		serveIndex(w, distFS)
	})
	mux.HandleFunc("/dashboard/", func(w http.ResponseWriter, r *http.Request) {
		serveIndex(w, distFS)
	})

	mux.HandleFunc("/assets/", func(w http.ResponseWriter, r *http.Request) {
		fileServer.ServeHTTP(w, r)
	})
}

func serveIndex(w http.ResponseWriter, distFS fs.FS) {
	index, err := fs.ReadFile(distFS, "index.html")
	if err != nil {
		http.Error(w, "dashboard not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if strings.Contains(string(index), "<script") {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Write(index)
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
				cfg.UpdateFrom(newCfg)
				log.Printf("config reloaded (task: %s)", cfg.GetCurrentTask())
			}
		case err := <-watcher.Errors:
			log.Printf("config watcher error: %v", err)
		}
	}
}
