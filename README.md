# AutoProf 🚀

[![Go Reference](https://pkg.go.dev/badge/github.com/asafshitrit/autoprof.svg)](https://pkg.go.dev/github.com/asafshitrit/autoprof)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

AutoProf is a robust tool and CI workflow for automatically collecting `pprof` data and applying **Profile-Guided Optimization (PGO)** to Go binaries.

## 🌟 Why AutoProf?

Go 1.21+ introduced PGO, which can improve CPU performance by 2-14%. However, managing the lifecycle of profiles (generating, validating, and comparing) is often manual and error-prone. 

AutoProf automates this by:
1.  **Validating** that relevant benchmarks exist.
2.  **Generating** fresh CPU profiles from those benchmarks.
3.  **Building** an optimized binary using the profile.
4.  **Comparing** performance (using `benchstat`) to prove the gain.
5.  **Reporting** results to Markdown and GitHub Step Summaries.

## � Installation

```bash
go install github.com/asafshitrit/autoprof/cmd/autoprof@latest
```

## �️ Usage

### Quick Start
Run AutoProf on your current package:
```bash
autoprof -bench BenchmarkHeavyTask
```

### Configuration (`.autoprof.yaml`)
Create a config file in your project root to persist settings:

```yaml
benchmark_regex: BenchmarkHeavyWork
pgo_path: profiles/default.pgo
target_package: .
binary_name: my-service
bench_count: 10
compare: true
report_path: autoprof_report.md
```

### Available Flags
| Flag | Description | Default |
|------|-------------|---------|
| `-config` | Path to config file | `.autoprof.yaml` |
| `-bench` | Benchmark name regex | `.` |
| `-pkg` | Target package to optimize | `.` |
| `-bin` | Output binary name | `app` |
| `-count` | Benchmark count for comparison | `10` |
| `-max-reg` | Fail build if regression > N% | `10.0` |
| `-visualize` | Generate SVG call graphs | `true` |
| `-report` | Path to save the MD report | `autoprof_report.md` |
| `-gh-token` | GitHub token for PR comments | (auto) |
| `-dry` | Dry run mode | `false` |
| `-v` | Verbose logging | `false` |

## 🤖 GitHub Actions

### Option 1: Use the AutoProf Action (Recommended)
Add this to your `.github/workflows/perf.yml`:

```yaml
- name: AutoProf PGO
  uses: asafshitrit/autoprof@v1
  with:
    bench: 'BenchmarkCriticalPath'
    pkg: './cmd/api'
    visualize: 'true'
```

### Option 2: Run manually
```yaml
jobs:
  optimize:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
      - name: AutoProf
        run: |
          go install github.com/asafshitrit/autoprof/cmd/autoprof@latest
          autoprof -bench .
```

AutoProf automatically detects GitHub Actions and writes a performance delta report and visual call graph directly to the **Step Summary**.

## 📖 Examples
See the [examples/basic](examples/basic) directory for a complete demonstration app.

## 🤝 Contributing
Contributions are welcome! Please see the [LICENSE](LICENSE) for details.
