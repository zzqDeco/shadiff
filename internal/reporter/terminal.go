package reporter

import (
	"fmt"
	"io"
	"os"

	"github.com/zzqDeco/shadiff/internal/model"
)

// TerminalReporter outputs reports to the terminal (with optional ANSI color).
type TerminalReporter struct {
	NoColor bool
}

func formatRequestTarget(req model.HTTPRequest) string {
	path := req.Path
	if path == "" {
		path = "/"
	}
	if req.Query != "" {
		return path + "?" + req.Query
	}
	return path
}

func (r *TerminalReporter) useColor() bool {
	return !r.NoColor && os.Getenv("NO_COLOR") == ""
}

func (r *TerminalReporter) colorize(code, text string) string {
	if !r.useColor() {
		return text
	}
	return code + text + "\033[0m"
}

func (r *TerminalReporter) Generate(results []model.DiffResult, summary model.DiffSummary, w io.Writer) error {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "━━ Shadiff Report ━━")
	fmt.Fprintln(w)

	for _, res := range results {
		method := res.Request.Method
		target := formatRequestTarget(res.Request)

		if res.Match {
			fmt.Fprintf(w, "  %s %-7s %s  %s\n",
				r.colorize("\033[32m", "✔"),
				method,
				target,
				r.colorize("\033[32m", "[MATCH]"),
			)
		} else {
			fmt.Fprintf(w, "  %s %-7s %s  %s\n",
				r.colorize("\033[31m", "✘"),
				method,
				target,
				r.colorize("\033[31m", "[DIFF]"),
			)
			for i, d := range res.Differences {
				prefix := "├"
				if i == len(res.Differences)-1 {
					prefix = "└"
				}

				if d.Ignored {
					label := d.Path
					if label == "" {
						label = d.Message
					}
					fmt.Fprintf(w, "    %s %s\n", prefix, r.colorize("\033[90m", fmt.Sprintf("%s: ignored(%s)", label, d.Rule)))
				} else {
					sevColor := "\033[31m" // red for error
					switch d.Severity {
					case model.SeverityWarning:
						sevColor = "\033[33m" // yellow
					case model.SeverityInfo:
						sevColor = "\033[36m" // cyan
					}

					if d.Path != "" {
						fmt.Fprintf(w, "    %s %s: %v ≠ %v\n", prefix, d.Path, d.Expected, d.Actual)
					} else {
						fmt.Fprintf(w, "    %s %s\n", prefix, d.Message)
					}
					fmt.Fprintf(w, "      %s\n", r.colorize(sevColor, fmt.Sprintf("severity: %s", d.Severity)))
				}
			}
		}
	}

	// Summary
	diffSummary := SummarizeDifferences(results)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "────────────────")
	fmt.Fprintf(w, "Total: %d records, %d matched, %d differences\n",
		summary.TotalCount, summary.MatchCount, summary.DiffCount)
	if diffSummary.Total() > 0 || diffSummary.Ignored > 0 {
		fmt.Fprintf(w, "Difference summary: HTTP=%d SQL=%d MongoDB=%d Redis=%d UnknownSideEffect=%d",
			diffSummary.HTTP, diffSummary.SQL, diffSummary.MongoDB, diffSummary.Redis, diffSummary.UnknownSideEffect)
		if diffSummary.Ignored > 0 {
			fmt.Fprintf(w, " Ignored=%d", diffSummary.Ignored)
		}
		fmt.Fprintln(w)
	}
	if summary.IgnoreCount > 0 {
		fmt.Fprintf(w, "Ignored: %d differences (rule matched)\n", summary.IgnoreCount)
	}
	if summary.ErrorCount > 0 {
		fmt.Fprintf(w, "Critical: %d error-level differences\n", summary.ErrorCount)
	}
	fmt.Fprintf(w, "Match rate: %s\n", r.colorize("\033[1m", fmt.Sprintf("%.1f%%", summary.MatchRate*100)))
	fmt.Fprintln(w)

	return nil
}
