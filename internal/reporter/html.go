package reporter

import (
	"fmt"
	"html/template"
	"io"

	"github.com/zzqDeco/shadiff/internal/model"
)

var htmlReportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"severityClass": func(s model.Severity) string {
		switch s {
		case model.SeverityError:
			return "error"
		case model.SeverityWarning:
			return "warning"
		default:
			return "info"
		}
	},
	"pct": func(f float64) string {
		return fmt.Sprintf("%.1f", f*100)
	},
	"requestTarget": formatRequestTarget,
}).Parse(htmlTemplate))

// HTMLReporter generates reports in HTML format
type HTMLReporter struct{}

func (r *HTMLReporter) Generate(results []model.DiffResult, summary model.DiffSummary, w io.Writer) error {
	data := struct {
		Summary           model.DiffSummary
		DifferenceSummary DifferenceSummary
		Results           []model.DiffResult
	}{
		Summary:           summary,
		DifferenceSummary: SummarizeDifferences(results),
		Results:           results,
	}

	return htmlReportTemplate.Execute(w, data)
}

const htmlTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<title>Shadiff Report</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 40px; background: #f5f5f5; color: #333; }
  h1 { color: #1a1a2e; }
  .summary { background: white; padding: 20px; border-radius: 8px; margin-bottom: 20px; box-shadow: 0 1px 3px rgba(0,0,0,0.1); }
  .summary .stat { display: inline-block; margin-right: 30px; }
  .summary .stat .value { font-size: 24px; font-weight: bold; }
  .summary .stat .label { color: #666; font-size: 14px; }
  .diff-summary { background: white; padding: 16px 20px; border-radius: 8px; margin-bottom: 20px; box-shadow: 0 1px 3px rgba(0,0,0,0.1); }
  .diff-summary .stat { display: inline-block; margin-right: 24px; }
  .diff-summary .value { font-size: 20px; font-weight: bold; }
  .diff-summary .label { color: #666; font-size: 13px; }
  .match-rate { color: #22c55e; }
  .record { background: white; padding: 16px; margin-bottom: 8px; border-radius: 6px; border-left: 4px solid #22c55e; box-shadow: 0 1px 2px rgba(0,0,0,0.05); }
  .record.has-diff { border-left-color: #ef4444; }
  .record .method { font-weight: bold; font-family: monospace; }
  .record .path { font-family: monospace; color: #555; }
  .record .status { float: right; font-weight: bold; }
  .record .status.match { color: #22c55e; }
  .record .status.diff { color: #ef4444; }
  .diffs { margin-top: 10px; padding-left: 20px; }
  .diff-item { padding: 4px 0; font-size: 14px; font-family: monospace; }
  .diff-item .path { color: #3b82f6; }
  .diff-item.ignored { color: #999; text-decoration: line-through; }
  .severity { font-size: 12px; padding: 2px 6px; border-radius: 3px; }
  .severity.error { background: #fee2e2; color: #dc2626; }
  .severity.warning { background: #fef3c7; color: #d97706; }
  .severity.info { background: #dbeafe; color: #2563eb; }
</style>
</head>
<body>
<h1>Shadiff Report</h1>

<div class="summary">
  <div class="stat">
    <div class="value">{{.Summary.TotalCount}}</div>
    <div class="label">Total Records</div>
  </div>
  <div class="stat">
    <div class="value" style="color:#22c55e">{{.Summary.MatchCount}}</div>
    <div class="label">Matched</div>
  </div>
  <div class="stat">
    <div class="value" style="color:#ef4444">{{.Summary.DiffCount}}</div>
    <div class="label">Differences</div>
  </div>
  <div class="stat">
    <div class="value match-rate">{{pct .Summary.MatchRate}}%</div>
    <div class="label">Match Rate</div>
  </div>
</div>

{{if or .DifferenceSummary.HTTP .DifferenceSummary.SQL .DifferenceSummary.MongoDB .DifferenceSummary.Redis .DifferenceSummary.UnknownSideEffect .DifferenceSummary.Ignored}}
<div class="diff-summary">
  <div class="stat"><span class="value">{{.DifferenceSummary.HTTP}}</span><div class="label">HTTP</div></div>
  <div class="stat"><span class="value">{{.DifferenceSummary.SQL}}</span><div class="label">SQL</div></div>
  <div class="stat"><span class="value">{{.DifferenceSummary.MongoDB}}</span><div class="label">MongoDB</div></div>
  <div class="stat"><span class="value">{{.DifferenceSummary.Redis}}</span><div class="label">Redis</div></div>
  <div class="stat"><span class="value">{{.DifferenceSummary.UnknownSideEffect}}</span><div class="label">Unknown Side Effects</div></div>
  <div class="stat"><span class="value">{{.DifferenceSummary.Ignored}}</span><div class="label">Ignored</div></div>
</div>
{{end}}

{{range .Results}}
<div class="record {{if not .Match}}has-diff{{end}}">
  <span class="status {{if .Match}}match{{else}}diff{{end}}">
    {{if .Match}}MATCH{{else}}DIFF{{end}}
  </span>
  <span class="method">{{.Request.Method}}</span>
  <span class="path">{{requestTarget .Request}}</span>

  {{if not .Match}}
  <div class="diffs">
    {{range .Differences}}
    <div class="diff-item {{if .Ignored}}ignored{{end}}">
      {{if .Ignored}}
        {{if .Path}}<span class="path">{{.Path}}</span>{{else}}{{.Message}}{{end}}: ignored ({{.Rule}})
      {{else}}
        {{if .Path}}<span class="path">{{.Path}}</span>: {{.Expected}} ≠ {{.Actual}}{{else}}{{.Message}}{{end}}
        <span class="severity {{severityClass .Severity}}">{{.Severity}}</span>
      {{end}}
    </div>
    {{end}}
  </div>
  {{end}}
</div>
{{end}}

<p style="color:#999;font-size:12px;margin-top:30px;">Generated by Shadiff</p>
</body>
</html>`
