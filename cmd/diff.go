package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zzqDeco/shadiff/internal/diff"
	"github.com/zzqDeco/shadiff/internal/logger"
	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/reporter"
	"github.com/zzqDeco/shadiff/internal/storage"

	"github.com/spf13/cobra"
)

var (
	diffSession       string
	diffRulesFile     string
	diffIgnoreOrder   bool
	diffIgnoreHeaders []string
	diffOutput        string
	diffOutputFile    string
	diffFailOn        string
)

var diffCmd = &cobra.Command{
	Use:   "diff",
	Short: "Compare behavioral differences between recorded and replayed traffic",
	Long: `Read recorded and replayed data, perform semantic-level comparison, and output a diff report.

Examples:
  shadiff diff -s abc123
  shadiff diff -s "user-module-migration" --ignore-order -r rules.yaml`,
	RunE: runDiff,
}

func init() {
	diffCmd.Flags().StringVarP(&diffSession, "session", "s", "", "Session ID or name (required)")
	diffCmd.Flags().StringVarP(&diffRulesFile, "rules", "r", "", "Diff rules file (JSON/YAML)")
	diffCmd.Flags().BoolVar(&diffIgnoreOrder, "ignore-order", false, "Ignore JSON array order")
	diffCmd.Flags().StringArrayVar(&diffIgnoreHeaders, "ignore-headers", nil, "Additional headers to ignore")
	diffCmd.Flags().StringVarP(&diffOutput, "output", "o", "terminal", "Output format: terminal, json")
	diffCmd.Flags().StringVar(&diffOutputFile, "output-file", "", "Write diff output to file instead of stdout")
	diffCmd.Flags().StringVar(&diffFailOn, "fail-on", "none", "Exit with failure on: none, diff, error")

	diffCmd.MarkFlagRequired("session")
	rootCmd.AddCommand(diffCmd)
}

func runDiff(cmd *cobra.Command, args []string) error {
	cfg := currentConfig()
	ignoreOrder := effectiveBool(cmd.Flags().Changed("ignore-order"), diffIgnoreOrder, cfg.Diff.IgnoreOrder)
	ignoreHeaders := effectiveStrings(cmd.Flags().Changed("ignore-headers"), diffIgnoreHeaders, cfg.Diff.IgnoreHeaders)
	rulesFile := effectiveString(cmd.Flags().Changed("rules"), diffRulesFile, cfg.Diff.RulesFile)

	outputFormat := currentDiffOutput(cmd)
	if err := validateDiffOutput(outputFormat); err != nil {
		return err
	}
	failPolicy := currentDiffFailOn(cmd)
	if err := validateDiffFailOn(failPolicy); err != nil {
		return err
	}
	outputFile := currentDiffOutputFile(cmd)

	// Initialize logger
	if err := logger.Init(currentLogDir(), effectiveLogLevel()); err != nil {
		return fmt.Errorf("failed to initialize logger: %w", err)
	}
	defer logger.Close()

	// Create storage
	store, err := storage.NewFileStore(currentDataDir())
	if err != nil {
		return fmt.Errorf("failed to create storage: %w", err)
	}

	// Find session
	sessionID, err := resolveSession(store, diffSession)
	if err != nil {
		return err
	}

	rules := diff.RulesFromConfig(cfg.Diff.Rules)
	if rulesFile != "" {
		fileRules, err := diff.LoadRulesFile(rulesFile)
		if err != nil {
			return fmt.Errorf("load rules file: %w", err)
		}
		rules = append(rules, fileRules...)
	}

	// Create diff engine
	engine := diff.NewEngine(store, diff.EngineConfig{
		SessionID:     sessionID,
		Rules:         rules,
		IgnoreOrder:   ignoreOrder,
		IgnoreHeaders: ignoreHeaders,
		MaxDiffs:      cfg.Diff.MaxDiffs,
	})

	// Execute diff
	results, err := engine.Run()
	if err != nil {
		return fmt.Errorf("diff failed: %w", err)
	}

	summary := diff.FormatDiffSummary(results)
	summary.SessionID = sessionID

	output := io.Writer(os.Stdout)
	var file *os.File
	if outputFile != "" {
		file, err = os.Create(outputFile)
		if err != nil {
			return fmt.Errorf("failed to create diff output file: %w", err)
		}
		defer file.Close()
		output = file
	}

	if err := writeDiffResults(outputFormat, results, summary, output, outputFile != ""); err != nil {
		return err
	}
	if outputFile != "" {
		fmt.Fprintf(os.Stdout, "Diff output written: %s\n", outputFile)
	}

	return enforceDiffFailOn(failPolicy, summary)
}

func writeDiffResults(outputFormat string, results []model.DiffResult, summary model.DiffSummary, w io.Writer, noColor bool) error {
	switch strings.ToLower(outputFormat) {
	case "", "terminal":
		return (&reporter.TerminalReporter{NoColor: noColor}).Generate(results, summary, w)
	case "json":
		return (&reporter.JSONReporter{}).Generate(results, summary, w)
	default:
		return fmt.Errorf("unsupported diff output format: %s", outputFormat)
	}
}

func currentDiffOutput(cmd *cobra.Command) string {
	if cmd != nil {
		flags := cmd.Flags()
		if flags != nil && flags.Lookup("output") != nil {
			if output, err := flags.GetString("output"); err == nil && output != "" {
				return output
			}
		}
	}
	if diffOutput == "" {
		return "terminal"
	}
	return diffOutput
}

func currentDiffOutputFile(cmd *cobra.Command) string {
	if cmd != nil {
		flags := cmd.Flags()
		if flags != nil && flags.Lookup("output-file") != nil {
			if outputFile, err := flags.GetString("output-file"); err == nil {
				return outputFile
			}
		}
	}
	return diffOutputFile
}

func currentDiffFailOn(cmd *cobra.Command) string {
	if cmd != nil {
		flags := cmd.Flags()
		if flags != nil && flags.Lookup("fail-on") != nil {
			if failOn, err := flags.GetString("fail-on"); err == nil && failOn != "" {
				return failOn
			}
		}
	}
	if diffFailOn == "" {
		return "none"
	}
	return diffFailOn
}

func validateDiffOutput(outputFormat string) error {
	switch strings.ToLower(outputFormat) {
	case "", "terminal", "json":
		return nil
	default:
		return fmt.Errorf("unsupported diff output format: %s", outputFormat)
	}
}

func validateDiffFailOn(failPolicy string) error {
	switch strings.ToLower(failPolicy) {
	case "", "none", "diff", "error":
		return nil
	default:
		return fmt.Errorf("unsupported diff fail-on policy: %s", failPolicy)
	}
}

func enforceDiffFailOn(failPolicy string, summary model.DiffSummary) error {
	switch strings.ToLower(failPolicy) {
	case "", "none":
		return nil
	case "diff":
		if summary.DiffCount > 0 {
			return fmt.Errorf("diff failure policy triggered: %d records differ", summary.DiffCount)
		}
	case "error":
		if summary.ErrorCount > 0 {
			return fmt.Errorf("diff failure policy triggered: %d error differences", summary.ErrorCount)
		}
	}
	return nil
}
