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
	"github.com/ruzenie/lazy-tool/internal/appserver/listener"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/logbuffer"
	"github.com/ruzenie/lazy-tool/internal/notify"
	"github.com/ruzenie/lazy-tool/internal/probes"
	"github.com/ruzenie/lazy-tool/internal/rules"
)

type serveOptions struct {
	ListenMode string
	Host       string
	Port       int
	SocketPath string
	AuthToken  string
	DevNoAuth  bool
}

func normalizeServeOptions(opts serveOptions, getenv func(string) string, configPort int) (serveOptions, error) {
	if strings.TrimSpace(opts.ListenMode) == "" {
		opts.ListenMode = "tcp"
	}
	if strings.TrimSpace(opts.Host) == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.Port == 0 {
		opts.Port = configPort
	}
	opts.AuthToken = strings.TrimSpace(getenv("LAZYTOOL_AUTH_TOKEN"))
	if opts.ListenMode == "tcp" {
		if err := listener.ValidateTCPHost(opts.Host); err != nil {
			return serveOptions{}, err
		}
		if opts.DevNoAuth {
			opts.AuthToken = ""
		}
		return opts, nil
	}
	if opts.DevNoAuth {
		return serveOptions{}, fmt.Errorf("--dev-no-auth is only allowed with --listen tcp")
	}
	if opts.AuthToken == "" {
		return serveOptions{}, fmt.Errorf("LAZYTOOL_AUTH_TOKEN is required for %s listener", opts.ListenMode)
	}
	if strings.TrimSpace(opts.SocketPath) == "" {
		return serveOptions{}, fmt.Errorf("--socket is required for %s listener", opts.ListenMode)
	}
	return opts, nil
}

func main() {
	cfgPath := flag.String("config", "configs/server.yaml", "config file path")
	rulesPath := flag.String("rules", "configs/rules.yaml", "rules file path")
	listenMode := flag.String("listen", "tcp", "listen mode: tcp, unix, ipc")
	listenHost := flag.String("host", "127.0.0.1", "tcp debug host")
	listenPort := flag.Int("port", 0, "tcp debug port; defaults to config server.port")
	socketPath := flag.String("socket", "", "unix socket path for ipc/unix mode")
	devNoAuth := flag.Bool("dev-no-auth", false, "disable auth for explicit tcp development only")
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

	serveOpts, err := normalizeServeOptions(serveOptions{
		ListenMode: *listenMode,
		Host:       *listenHost,
		Port:       *listenPort,
		SocketPath: *socketPath,
		DevNoAuth:  *devNoAuth,
	}, os.Getenv, cfg.Server.Port)
	if err != nil {
		log.Fatalf("server options: %v", err)
	}
	ln, err := listener.New(listener.Options{
		Mode:       listener.Mode(serveOpts.ListenMode),
		Host:       serveOpts.Host,
		Port:       serveOpts.Port,
		SocketPath: serveOpts.SocketPath,
	})
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	defer ln.Close()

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
	handler := appserver.RequireBearerAuth(apiServer.Router(), serveOpts.AuthToken)
	httpServer := &http.Server{
		Handler: handler,
	}
	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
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

	fmt.Printf("lazy-tool running on %s\n", ln.Addr().String())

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
