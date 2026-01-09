package autoprof

import (
	"context"
	"io"
	"testing"
)

type mockRunner struct {
	runFunc            func(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error
	combinedOutputFunc func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func (m *mockRunner) Run(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error {
	return m.runFunc(ctx, stdout, stderr, name, args...)
}

func (m *mockRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return m.combinedOutputFunc(ctx, name, args...)
}

func TestLoadConfig(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		cfg, err := LoadConfig("non-existent.yaml")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.BinaryName != "app" {
			t.Errorf("expected binary_name 'app', got %s", cfg.BinaryName)
		}
	})
}

func TestEngine_ValidateBenchmarks(t *testing.T) {
	ctx := context.Background()
	mock := &mockRunner{
		combinedOutputFunc: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return []byte("BenchmarkHeavyWork\n"), nil
		},
	}

	engine := NewEngine(Config{BenchmarkRegex: "BenchmarkHeavyWork"}).WithRunner(mock)
	err := engine.validateBenchmarks(ctx)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	mock.combinedOutputFunc = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("No benchmarks found\n"), nil
	}
	err = engine.validateBenchmarks(ctx)
	if err == nil {
		t.Error("expected error for no benchmarks, got nil")
	}
}

func BenchmarkThresholdCheck(b *testing.B) {
	engine := NewEngine(Config{MaxRegression: 10.0})
	data := []byte("HeavyWork-10   5.933µ ± 19%   5.194µ ± 10%  -12.46% (p=0.002 n=10)\n")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = engine.checkThresholds(data)
	}
}
