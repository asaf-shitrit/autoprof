#!/bin/bash

# Exit on error
set -e

echo "--- Step 1: Cleaning up previous artifacts ---"
rm -f default.pgo cpu.pprof autoprof-basic autoprof-pgo

echo "--- Step 2: Building basic binary (No PGO) ---"
go build -o autoprof-basic .

echo "--- Step 3: Running benchmarks to collect profile ---"
# Collect CPU profile during benchmark
go test -bench=BenchmarkHeavyWork -cpuprofile=cpu.pprof

# Rename to default.pgo - Go 1.21+ picks this up automatically if -pgo=auto is used (default)
# or we can specify it explicitly.
mv cpu.pprof default.pgo

echo "--- Step 4: Building optimized binary (With PGO) ---"
go build -pgo=default.pgo -o autoprof-pgo .

echo "--- Step 5: Comparing Performance ---"
echo "Running Basic Binary Benchmark..."
go test -bench=BenchmarkHeavyWork -count=5 > basic_bench.txt

echo "Running PGO Binary Benchmark..."
# Note: To really compare the BUILT binaries, we should probably benchmark the binaries themselves
# but using `go test` with the source and the pprof file in the dir is how PGO is typically verified in Go.
# The compiler will see default.pgo and apply optimizations.
go test -pgo=default.pgo -bench=BenchmarkHeavyWork -count=5 > pgo_bench.txt

if command -v benchstat &> /dev/null
then
    echo "--- Comparison Results (benchstat) ---"
    benchstat basic_bench.txt pgo_bench.txt
else
    echo "--- Basic Bench Results ---"
    cat basic_bench.txt
    echo "--- PGO Bench Results ---"
    cat pgo_bench.txt
    echo "Tip: Install 'benchstat' (go install golang.org/x/perf/cmd/benchstat@latest) for better comparison."
fi

echo "--- Done! ---"
