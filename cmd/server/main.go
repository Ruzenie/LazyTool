package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/ruzenie/lazy-tool/internal/appserver"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/logbuffer"
	"github.com/ruzenie/lazy-tool/internal/notify"
	"github.com/ruzenie/lazy-tool/internal/probes"
	"github.com/ruzenie/lazy-tool/internal/rules"
)

func main() {
	cfgPath := flag.String("config", "configs/server.yaml", "config file path")
	rulesPath := flag.String("rules", "configs/rules.yaml", "rules file path")
	flag.Parse()

	// Route slog and the standard logger through the in-memory ring buffer so
	// recent backend logs are exposed via GET /api/logs while still printing to
	// stderr (captured by GoServerManager's /tmp log file).
	slog.SetDefault(slog.New(logbuffer.NewHandler(
		logbuffer.Default(),
		slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}),
	)))
	log.SetOutput(slog.NewLogLogger(slog.Default().Handler(), slog.LevelInfo).Writer())
	// Route chi's request logger through the standard logger (now redirected into
	// slog) so HTTP access logs also land in the /api/logs ring buffer.
	middleware.DefaultLogger = middleware.RequestLogger(&middleware.DefaultLogFormatter{
		Logger:  log.Default(),
		NoColor: true,
	})

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	os.MkdirAll(cfg.Server.DataDir, 0755)
	storePath := cfg.Server.DataDir + "/lazy-tool.db"
	store, err := core.NewStore(storePath)
	if err != nil {
		log.Fatalf("open store %q: %v", storePath, err)
	}
	defer store.Close()

	bus := core.NewEventBus()

	ruleList, err := rules.ParseFile(*rulesPath)
	if err != nil {
		log.Fatalf("parse rules: %v", err)
	}
	engine := rules.NewEngine(ruleList)

	execMgr := executors.NewManager()
	execMgr.Register(executors.NewScriptExecutor())
	execMgr.Register(executors.NewCodexExecutor())
	execMgr.Register(executors.NewClaudeExecutor(cfg.Providers["claude"].DefaultModel))
	execMgr.Register(executors.NewOpenCodeExecutor())

	notifiers := map[string]notify.Notifier{
		"desktop": notify.NewDesktopNotifier(),
	}
	if tc, ok := cfg.Notify["telegram"]; ok && tc.BotToken != "" {
		notifiers["telegram"] = notify.NewTelegramNotifier(tc.BotToken, tc.ChatID)
	}
	if wc, ok := cfg.Notify["webhook"]; ok && wc.URL != "" {
		notifiers["webhook"] = notify.NewWebhookNotifier(wc.URL)
	}

	var llmClient discussion.LLMClient
	if len(cfg.Providers) > 0 {
		llmClient = discussion.NewMultiLLMClient(cfg.Providers)
	}

	scheduler := core.NewScheduler(bus, store, engine, execMgr, notifiers)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go scheduler.Start(ctx)

	apiServer := appserver.New(appserver.Options{
		Store:           store,
		Bus:             bus,
		ExecutorManager: execMgr,
		Discussion: appserver.DiscussionConfig{
			MaxRounds:        cfg.Discussion.MaxRounds,
			MaxTokensPerTurn: cfg.Discussion.MaxTokensPerTurn,
			ConsensusThresh:  cfg.Discussion.ConsensusThresh,
		},
		Config:     cfg,
		ConfigPath: *cfgPath,
		LLMClient:  llmClient,
	})
	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: apiServer.Router(),
	}
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()

	probe := probes.NewMacOSProbe("local-mac", deviceName())
	probe.Start(ctx)
	go func() {
		for ev := range probe.Subscribe() {
			bus.Publish(core.Event{Type: "device.update", Payload: ev})
		}
	}()

	fmt.Printf("lazy-tool running on :%d\n", cfg.Server.Port)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	httpServer.Shutdown(shutdownCtx)

	cancel()
	probe.Stop()
	fmt.Println("shut down complete")
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

func deviceName() string {
	return chooseDeviceName(
		macSystemName("ComputerName"),
		macSystemName("LocalHostName"),
		hostname(),
	)
}

func chooseDeviceName(computerName, localHostName, hostName string) string {
	for _, candidate := range []string{computerName, localHostName, hostName} {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" {
			return candidate
		}
	}
	return "Mac"
}

func macSystemName(key string) string {
	output, err := exec.Command("scutil", "--get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}
