package main

import (
	"flag"
	"log"
	"log/slog"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jjournet/tgr/config"
	"github.com/jjournet/tgr/github"
	"github.com/jjournet/tgr/tui"
)

func main() {
	// Parse flags
	loginFlag := flag.Bool("login", false, "Ignore GH_TOKEN/GitHub CLI credentials and show the login window to enter a token")
	flag.Parse()

	// Load config
	cfg, err := config.LoadConfig()
	if err != nil {
		// Fallback to default if loading fails, but try to log it later
		cfg = &config.Config{LogLevel: "INFO"}
	}

	// Setup logging
	f, err := os.OpenFile("log.txt", os.O_RDWR|os.O_CREATE|os.O_APPEND, 0666)
	if err != nil {
		log.Fatalf("Error opening log file: %v", err)
	}
	defer f.Close()

	// Set log level
	var level slog.Level
	switch strings.ToUpper(cfg.LogLevel) {
	case "DEBUG":
		level = slog.LevelDebug
	case "INFO":
		level = slog.LevelInfo
	case "WARN":
		level = slog.LevelWarn
	case "ERROR":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: level,
	}
	logger := slog.New(slog.NewTextHandler(f, opts))
	slog.SetDefault(logger)
	// Redirect standard log to file as well for dependencies
	log.SetOutput(f)

	slog.Debug("Starting tgr")

	// Initialize Auth Service
	authService, err := github.NewAuthService()
	if err != nil {
		slog.Error("Error initializing auth service", "error", err)
		os.Exit(1)
	}

	// Find a token: env vars, tgr's store, then the GitHub CLI.
	var resolved github.ResolvedToken
	if !*loginFlag {
		resolved = github.ResolveToken(authService)
	}

	if resolved.Source == github.SourceNone {
		// Prefill with any stored token so --login can be used to edit it.
		stored, _ := authService.GetToken()
		p := tea.NewProgram(tui.NewLoginModel(authService, stored))
		m, err := p.Run()
		if err != nil {
			slog.Error("Error running login", "error", err)
			os.Exit(1)
		}
		loginModel, ok := m.(tui.LoginModel)
		if !ok || !loginModel.Success() {
			slog.Debug("Login cancelled")
			os.Exit(0)
		}
		resolved = loginModel.Result()
		resolved.Source = github.SourceStored
	}
	token := resolved.Token

	// Create centralized GitHub service
	ghService := github.NewGitHubService(token)

	// Create initial model
	initialModel := tui.NewApp(ghService)

	// Start the program
	p := tea.NewProgram(
		initialModel,
		tea.WithAltScreen(),
	)

	if _, err := p.Run(); err != nil {
		slog.Error("Error running program", "error", err)
		os.Exit(1)
	}
}
