// Command capcheck reconciles supplier capacity commitments against an OEM's
// production plan. It reads supplier submission files and a JSON configuration,
// then checks capacity coverage, raw-material quota duplication and delivery
// timing, emitting a gap/conflict report and a stable exit code.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/oem-battery/capcheck/internal/config"
	"github.com/oem-battery/capcheck/internal/input"
	"github.com/oem-battery/capcheck/internal/model"
	"github.com/oem-battery/capcheck/internal/reconcile"
	"github.com/oem-battery/capcheck/internal/report"
)

const version = "capcheck 1.0.0"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage(os.Stderr)
		os.Exit(3)
	}
	switch args[0] {
	case "check":
		os.Exit(runCheck(args[1:]))
	case "validate":
		os.Exit(runValidate(args[1:]))
	case "version":
		fmt.Println(version)
		os.Exit(0)
	case "-h", "--help", "help":
		printUsage(os.Stdout)
		os.Exit(0)
	default:
		fmt.Fprintf(os.Stderr, "error: unknown command %q\n", args[0])
		printUsage(os.Stderr)
		os.Exit(3)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "capcheck - capacity reconciliation for power battery & key component supply")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  capcheck check --config <file> [--out <file>]")
	fmt.Fprintln(w, "  capcheck validate --config <file>")
	fmt.Fprintln(w, "  capcheck version")
	fmt.Fprintln(w, "  capcheck --help")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --config   path to the JSON configuration file (required)")
	fmt.Fprintln(w, "  --out      path to write the JSON report (overrides config output_path)")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Exit codes:")
	fmt.Fprintln(w, "  0  normal - all checks passed")
	fmt.Fprintln(w, "  1  capacity gap - committed capacity does not cover demand")
	fmt.Fprintln(w, "  2  quota or delivery conflict")
	fmt.Fprintln(w, "  3  input missing or format error")
}

func runCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { printUsage(os.Stderr) }
	configPath := fs.String("config", "", "path to config JSON file (required)")
	outPath := fs.String("out", "", "path to write JSON report (overrides config output_path)")
	if err := fs.Parse(args); err != nil {
		return 3
	}
	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "error: --config is required")
		return 3
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		return 3
	}

	loaded := input.NewLoader(cfg).Load(context.Background())
	rec := reconcile.New(cfg)
	result := rec.Run(loaded.Submissions)
	result.Issues = append(loaded.Issues, result.Issues...)
	result.SkippedFiles = loaded.Skipped
	sortIssues(result.Issues)

	path := *outPath
	if path == "" {
		path = cfg.OutputPath
	}
	if path == "" {
		path = "capcheck-report.json"
	}
	code := report.ExitCode(result, nil)
	if err := report.WriteJSON(path, result, code); err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to write report %q: %v\n", path, err)
	}
	report.PrintSummary(os.Stdout, result, code)
	return code
}

func runValidate(args []string) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { printUsage(os.Stderr) }
	configPath := fs.String("config", "", "path to config JSON file (required)")
	if err := fs.Parse(args); err != nil {
		return 3
	}
	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "error: --config is required")
		return 3
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		return 3
	}
	loaded := input.NewLoader(cfg).Load(context.Background())
	fmt.Println("Validation passed.")
	fmt.Printf("Rows loaded: %d, skipped: %d, data quality issues: %d\n",
		len(loaded.Submissions), len(loaded.Skipped), len(loaded.Issues))
	for _, iss := range loaded.Issues {
		fmt.Printf("  %s\n", report.FormatIssue(iss))
	}
	for _, s := range loaded.Skipped {
		fmt.Printf("  skipped: %s\n", s)
	}
	return 0
}

func sortIssues(issues []model.Issue) {
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Type != issues[j].Type {
			return issues[i].Type < issues[j].Type
		}
		if issues[i].File != issues[j].File {
			return issues[i].File < issues[j].File
		}
		if issues[i].Line != issues[j].Line {
			return issues[i].Line < issues[j].Line
		}
		return issues[i].Detail < issues[j].Detail
	})
}
