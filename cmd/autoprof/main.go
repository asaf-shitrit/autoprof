package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/asafshitrit/autoprof/pkg/autoprof"
)

func main() {
	// 1. Parse config path first (using a temporary flag set or just manual check)
	var configPath string
	var verbose bool
	for i, arg := range os.Args {
		if arg == "-config" && i+1 < len(os.Args) {
			configPath = os.Args[i+1]
		}
		if arg == "-v" {
			verbose = true
		}
	}
	if configPath == "" {
		configPath = ".autoprof.yaml"
	}

	// 2. Setup Logging Early
	logLevel := slog.LevelInfo
	if verbose {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}))

	// 3. Load Config (with defaults)
	cfg, err := autoprof.LoadConfig(configPath)
	if err != nil && !os.IsNotExist(err) {
		logger.Warn("failed to load config file", "path", configPath, "error", err)
	}

	// 4. Define All Flags once, using config values as defaults
	flag.StringVar(&cfg.BenchmarkRegex, "bench", cfg.BenchmarkRegex, "Benchmark name to run (regex)")
	flag.StringVar(&cfg.PGOPath, "pgo", cfg.PGOPath, "Output PGO profile path")
	flag.StringVar(&cfg.TargetPackage, "pkg", cfg.TargetPackage, "Package to optimize")
	flag.StringVar(&cfg.BinaryName, "bin", cfg.BinaryName, "Base name for generated binaries")
	flag.IntVar(&cfg.BenchCount, "count", cfg.BenchCount, "Number of benchmark iterations for comparison")
	flag.BoolVar(&cfg.Compare, "compare", cfg.Compare, "Compare performance after optimization")
	flag.BoolVar(&cfg.Visualize, "visualize", cfg.Visualize, "Generate interactive SVG call graph")
	flag.Float64Var(&cfg.MaxRegression, "max-reg", cfg.MaxRegression, "Fail if performance regresses by more than N percent")
	flag.BoolVar(&cfg.DryRun, "dry", cfg.DryRun, "Dry run mode (don't write files or run mutations)")
	flag.StringVar(&cfg.ReportPath, "report", cfg.ReportPath, "Path to save the markdown report")
	flag.StringVar(&cfg.GithubToken, "gh-token", cfg.GithubToken, "GitHub token for PR comments")
	flag.StringVar(&cfg.EventPath, "gh-event", cfg.EventPath, "Path to GitHub event JSON")
	// Re-define these so they show up in help
	flag.StringVar(&configPath, "config", configPath, "Path to config file")
	flag.BoolVar(&verbose, "v", verbose, "Enable verbose logging")

	flag.Parse()

	// 4.5 Auto-detect GitHub CI environment if flags not set
	if cfg.GithubToken == "" {
		cfg.GithubToken = os.Getenv("GITHUB_TOKEN")
	}
	if cfg.EventPath == "" {
		cfg.EventPath = os.Getenv("GITHUB_EVENT_PATH")
	}

	cfg.Logger = logger

	// 5. Context with Cancellation
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 6. Execution
	engine := autoprof.NewEngine(cfg)
	if err := engine.Run(ctx); err != nil {
		if ctx.Err() != nil {
			logger.Error("process interrupted by user")
			os.Exit(1)
		}
		logger.Error("autoprof failed", "error", err)
		os.Exit(1)
	}

	if !cfg.DryRun {
		fmt.Println("\n✨ AutoProf completed successfully!")
	}
}
