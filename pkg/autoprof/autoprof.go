package autoprof

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	BenchmarkRegex string `yaml:"benchmark_regex"`
	PGOPath        string `yaml:"pgo_path"`
	TargetPackage  string `yaml:"target_package"`
	BinaryName     string `yaml:"binary_name"`
	BenchCount     int    `yaml:"bench_count"`
	Compare        bool   `yaml:"compare"`
	Visualize      bool   `yaml:"visualize"`
	MaxRegression  float64 `yaml:"max_regression_pct"` // Fail if > N% slower
	MaxAllocChange float64 `yaml:"max_alloc_change_pct"` // Fail if > N% more allocs
	DryRun         bool   `yaml:"dry_run"`
	ReportPath     string `yaml:"report_path"`
	GithubToken    string `yaml:"github_token"`
	EventPath      string `yaml:"event_path"`
	Logger         *slog.Logger `yaml:"-"`
}

func LoadConfig(path string) (Config, error) {
	var cfg Config
	// Defaults
	cfg.BenchmarkRegex = "."
	cfg.PGOPath = "default.pgo"
	cfg.TargetPackage = "."
	cfg.BinaryName = "app"
	cfg.BenchCount = 10
	cfg.Compare = true
	cfg.Visualize = true
	cfg.MaxRegression = 10.0 // Default 10%
	cfg.ReportPath = "autoprof_report.md"

	if _, err := os.Stat(path); err == nil {
		data, err := os.ReadFile(path)
		if err != nil {
			return cfg, err
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}


type Runner interface {
	Run(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error
	CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error)
}

type realRunner struct{}

func (r *realRunner) Run(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func (r *realRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

type Engine struct {
	cfg    Config
	runner Runner
}

func NewEngine(cfg Config) *Engine {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return &Engine{
		cfg:    cfg,
		runner: &realRunner{},
	}
}

func (e *Engine) WithRunner(r Runner) *Engine {
	e.runner = r
	return e
}

func (e *Engine) Run(ctx context.Context) error {
	if e.cfg.DryRun {
		e.cfg.Logger.Info("🌵 DRY RUN MODE ENABLED - no changes will be made")
	}

	e.cfg.Logger.Info("starting autoprof flow", "package", e.cfg.TargetPackage)

	// 1. Tool check
	if err := e.ensureTools(ctx); err != nil {
		return fmt.Errorf("tool check failed: %w", err)
	}

	// 2. Validate benchmarks exist
	if err := e.validateBenchmarks(ctx); err != nil {
		return fmt.Errorf("benchmark validation failed: %w", err)
	}

	// 3. Profile Generation
	if err := e.GenerateProfile(ctx); err != nil {
		return fmt.Errorf("profile generation failed: %w", err)
	}

	// 4. Build with PGO
	if err := e.BuildWithPGO(ctx); err != nil {
		return fmt.Errorf("build with PGO failed: %w", err)
	}

	// 5. Comparison & Reporting
	var finalReport string
	if e.cfg.Compare {
		report, err := e.ComparePerformance(ctx)
		if err != nil {
			e.cfg.Logger.Warn("comparison failed", "error", err)
		}
		finalReport = report
	}

	// 6. Visualization
	if e.cfg.Visualize {
		if err := e.GenerateVisuals(ctx); err != nil {
			e.cfg.Logger.Warn("visualization failed", "error", err)
		}
	}

	// 7. GitHub PR Commenting
	if finalReport != "" && e.cfg.GithubToken != "" && e.cfg.EventPath != "" {
		if err := e.postToGitHub(ctx, finalReport); err != nil {
			e.cfg.Logger.Warn("failed to post github comment", "error", err)
		}
	}

	return nil
}

func (e *Engine) postToGitHub(ctx context.Context, report string) error {
	// 1. Get PR Number from event path
	data, err := os.ReadFile(e.cfg.EventPath)
	if err != nil {
		return fmt.Errorf("failed to read event file: %w", err)
	}

	// Define minimal structure for PR event
	var event struct {
		Number      int `json:"number"`
		PullRequest struct {
			Number int `json:"number"`
		} `json:"pull_request"`
	}

	if err := json.Unmarshal(data, &event); err != nil {
		return fmt.Errorf("failed to unmarshal github event: %w", err)
	}

	prNum := event.PullRequest.Number
	if prNum == 0 {
		prNum = event.Number
	}

	if prNum == 0 {
		e.cfg.Logger.Debug("not a pull request event or PR number not found, skipping comment")
		return nil
	}

	repo := os.Getenv("GITHUB_REPOSITORY")
	if repo == "" {
		return fmt.Errorf("GITHUB_REPOSITORY env var not set")
	}

	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/issues/%d/comments", repo, prNum)

	e.cfg.Logger.Info("posting report to GitHub PR", "url", apiURL)

	body := fmt.Sprintf("{\"body\": %q}", report)
	req, _ := http.NewRequestWithContext(ctx, "POST", apiURL, strings.NewReader(body))
	req.Header.Set("Authorization", "token "+e.cfg.GithubToken)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("github api error (%d): %s", resp.StatusCode, string(respBody))
	}

	e.cfg.Logger.Info("successfully posted comment to GitHub PR")
	return nil
}

func (e *Engine) ensureTools(ctx context.Context) error {
	tools := []string{"go"}
	for _, t := range tools {
		if _, err := exec.LookPath(t); err != nil {
			return fmt.Errorf("%s not found in PATH", t)
		}
	}
	return nil
}

func (e *Engine) validateBenchmarks(ctx context.Context) error {
	e.cfg.Logger.Debug("validating benchmarks")
	out, err := e.runner.CombinedOutput(ctx, "go", "test", "-list", e.cfg.BenchmarkRegex, e.cfg.TargetPackage)
	if err != nil {
		return fmt.Errorf("failed to list benchmarks: %w (%s)", err, string(out))
	}

	if !strings.Contains(string(out), "Benchmark") {
		return fmt.Errorf("no benchmarks found matching regex: %s", e.cfg.BenchmarkRegex)
	}
	return nil
}

func (e *Engine) GenerateProfile(ctx context.Context) error {
	if e.cfg.DryRun {
		e.cfg.Logger.Info("[DryRun] would generate profile", "output", e.cfg.PGOPath)
		return nil
	}

	dir := filepath.Dir(e.cfg.PGOPath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory for profile: %w", err)
		}
	}

	e.cfg.Logger.Info("generating CPU and Memory profiles", "bench", e.cfg.BenchmarkRegex)
	
	memProfile := strings.TrimSuffix(e.cfg.PGOPath, filepath.Ext(e.cfg.PGOPath)) + ".mem.pprof"
	args := []string{"test", "-bench", e.cfg.BenchmarkRegex, "-cpuprofile", e.cfg.PGOPath, "-memprofile", memProfile, e.cfg.TargetPackage}
	
	start := time.Now()
	if err := e.runner.Run(ctx, os.Stdout, os.Stderr, "go", args...); err != nil {
		return err
	}
	e.cfg.Logger.Info("profiles generated successfully", "cpu", e.cfg.PGOPath, "mem", memProfile, "duration", time.Since(start))
	return nil
}

func (e *Engine) BuildWithPGO(ctx context.Context) error {
	outBin := fmt.Sprintf("%s-optimized", e.cfg.BinaryName)
	if e.cfg.DryRun {
		e.cfg.Logger.Info("[DryRun] would build optimized binary", "pgo", e.cfg.PGOPath, "output", outBin)
		return nil
	}

	e.cfg.Logger.Info("building optimized binary", "pgo", e.cfg.PGOPath, "output", outBin)

	args := []string{"build", "-pgo", e.cfg.PGOPath, "-o", outBin, e.cfg.TargetPackage}
	if err := e.runner.Run(ctx, os.Stdout, os.Stderr, "go", args...); err != nil {
		return err
	}
	e.cfg.Logger.Info("optimized binary built", "path", outBin)
	return nil
}

func (e *Engine) ComparePerformance(ctx context.Context) (string, error) {
	if e.cfg.DryRun {
		e.cfg.Logger.Info("[DryRun] would compare performance")
		return "", nil
	}

	e.cfg.Logger.Info("starting performance comparison", "count", e.cfg.BenchCount)

	tmpDir := os.TempDir()
	basicFile := filepath.Join(tmpDir, fmt.Sprintf("basic-%d.txt", time.Now().UnixNano()))
	pgoFile := filepath.Join(tmpDir, fmt.Sprintf("pgo-%d.txt", time.Now().UnixNano()))
	
	defer os.Remove(basicFile)
	defer os.Remove(pgoFile)

	if err := e.runBench(ctx, "off", basicFile); err != nil {
		return "", fmt.Errorf("basic bench failed: %w", err)
	}

	if err := e.runBench(ctx, e.cfg.PGOPath, pgoFile); err != nil {
		return "", fmt.Errorf("pgo bench failed: %w", err)
	}

	benchstat, err := exec.LookPath("benchstat")
	if err != nil {
		e.cfg.Logger.Warn("benchstat not found, skipping pretty report")
		return "", nil
	}

	fmt.Println("\n--- Performance Comparison (PGO vs Basic) ---")
	if err := e.runner.Run(ctx, os.Stdout, os.Stderr, benchstat, basicFile, pgoFile); err != nil {
		e.cfg.Logger.Warn("benchstat execution failed", "error", err)
	}

	// Generate Report Metadata
	statOut, _ := e.runner.CombinedOutput(ctx, benchstat, basicFile, pgoFile)
	
	// Binary Size Info
	basicBin := e.cfg.BinaryName + "-baseline"
	optBin := e.cfg.BinaryName + "-optimized"
	e.runner.Run(ctx, nil, nil, "go", "build", "-o", basicBin, e.cfg.TargetPackage)
	defer os.Remove(basicBin)
	
	sizeBasic := e.getFileSize(basicBin)
	sizeOpt := e.getFileSize(optBin)
	
	// Top Hotspots
	topCPU, _ := e.runner.CombinedOutput(ctx, "go", "tool", "pprof", "-top", "-nodecount=5", e.cfg.PGOPath)

	report := fmt.Sprintf("# AutoProf Optimization Report\n\nGenerated: %s\n\n"+
		"## ⚡ Performance Results\n```\n%s\n```\n\n"+
		"## 📦 Binary Analysis\n- **Baseline size:** %s\n- **Optimized size:** %s\n- **Size delta:** %s\n\n"+
		"## 🔥 Top CPU Hotspots\n```\n%s\n```\n", 
		time.Now().Format(time.RFC1123), 
		string(statOut),
		formatSize(sizeBasic), 
		formatSize(sizeOpt),
		formatSizeDelta(sizeBasic, sizeOpt),
		string(topCPU))

	if e.cfg.ReportPath != "" {
		if err := os.WriteFile(e.cfg.ReportPath, []byte(report), 0644); err != nil {
			e.cfg.Logger.Warn("failed to write report file", "path", e.cfg.ReportPath, "error", err)
		} else {
			e.cfg.Logger.Info("report saved", "path", e.cfg.ReportPath)
		}
	}

	// If in GitHub Actions, also write to Step Summary
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		f, _ := os.OpenFile(summary, os.O_APPEND|os.O_WRONLY, 0644)
		defer f.Close()
		fmt.Fprint(f, report)
	}

	// Threshold Check
	if err := e.checkThresholds(statOut); err != nil {
		fmt.Printf("\n🔴 REGRESSION DETECTED: %v\n", err)
		return report, err
	}

	return report, nil
}

func (e *Engine) checkThresholds(statData []byte) error {
	lines := strings.Split(string(statData), "\n")
	for _, line := range lines {
		if !strings.Contains(line, "%") { continue }
		// Simple percentage parser from benchstat output line:
		// HeavyWork-10   5.933µ ± 19%   5.194µ ± 10%  -12.46% (p=0.002 n=10)
		parts := strings.Fields(line)
		for _, p := range parts {
			if strings.HasSuffix(p, "%") && (strings.HasPrefix(p, "+") || strings.HasPrefix(p, "-")) {
				val := 0.0
				fmt.Sscanf(p, "%f%%", &val)
				if val > e.cfg.MaxRegression {
					return fmt.Errorf("performance regressed by %.2f%% (limit: %.2f%%)", val, e.cfg.MaxRegression)
				}
			}
		}
	}
	return nil
}

func (e *Engine) GenerateVisuals(ctx context.Context) error {
	if e.cfg.DryRun {
		e.cfg.Logger.Info("[DryRun] would generate visualization")
		return nil
	}

	svgPath := strings.TrimSuffix(e.cfg.PGOPath, filepath.Ext(e.cfg.PGOPath)) + ".svg"
	e.cfg.Logger.Info("generating call graph visualization", "output", svgPath)

	// go tool pprof -svg -output=graph.svg profile.pprof
	// Note: output flag must be handled carefully. Some pprof versions use -output, others use > redirect.
	// We'll use redirection via Runner.Run
	f, err := os.Create(svgPath)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := e.runner.Run(ctx, f, os.Stderr, "go", "tool", "pprof", "-svg", e.cfg.PGOPath); err != nil {
		e.cfg.Logger.Warn("failed to generate SVG graph (is graphviz installed?)", "error", err)
		return err
	}

	// If in GitHub Actions, add to summary
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		sf, _ := os.OpenFile(summary, os.O_APPEND|os.O_WRONLY, 0644)
		defer sf.Close()
		fmt.Fprintf(sf, "\n### 📊 Visual Profile\n")
		fmt.Fprintf(sf, "- [Download PGO Profile](./%s)\n", e.cfg.PGOPath)
		fmt.Fprintf(sf, "- [Interactive Call Graph](./%s) (Open in browser)\n", svgPath)
		fmt.Fprintf(sf, "\n> To view the full interactive web UI locally, run: `go tool pprof -http=:8080 %s`\n", e.cfg.PGOPath)
	}

	return nil
}

func (e *Engine) runBench(ctx context.Context, pgoValue string, outFile string) error {
	args := []string{"test", "-bench", e.cfg.BenchmarkRegex, "-benchmem", "-count", fmt.Sprintf("%d", e.cfg.BenchCount)}
	if pgoValue != "" {
		args = append(args, "-pgo", pgoValue)
	}
	args = append(args, e.cfg.TargetPackage)

	f, err := os.Create(outFile)
	if err != nil {
		return err
	}
	defer f.Close()

	e.cfg.Logger.Info("running benchmark suite", "pgo_value", pgoValue)
	return e.runner.Run(ctx, f, os.Stderr, "go", args...)
}
func (e *Engine) getFileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func formatSize(b int64) string {
	if b < 1024 { return fmt.Sprintf("%d B", b) }
	if b < 1024*1024 { return fmt.Sprintf("%.2f KB", float64(b)/1024) }
	return fmt.Sprintf("%.2f MB", float64(b)/(1024*1024))
}

func formatSizeDelta(old, new int64) string {
	diff := new - old
	if old == 0 { return "N/A" }
	pct := float64(diff) / float64(old) * 100
	sign := "+"
	if diff < 0 { sign = "" }
	return fmt.Sprintf("%s%s (%.2f%%)", sign, formatSize(diff), pct)
}
