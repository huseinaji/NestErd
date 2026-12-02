package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nesterd/nester/internal/pipeline"
	"github.com/nesterd/nester/internal/reconciler"
	"github.com/nesterd/nester/internal/schema"
)

var (
	flagDiffSource string
	flagDiffTarget string
	flagDiffStrict bool
	flagDiffJSON   bool
)

var diffCmd = &cobra.Command{
	Use:   "diff",
	Short: "Compare schemas between entities and migrations to detect drift",
	Example: `  nester diff --source entities --target migrations
  nester diff --source entities --target migrations --strict`,
	RunE: func(cmd *cobra.Command, args []string) error {
		srcRes, err := pipeline.Run(pipeline.Options{
			ProjectDir: flagPath,
			ConfigPath: flagConfig,
			Source:     flagDiffSource,
			Include:    flagInclude,
			Exclude:    flagExclude,
		})
		if err != nil {
			return err
		}

		tgtRes, err := pipeline.Run(pipeline.Options{
			ProjectDir: flagPath,
			ConfigPath: flagConfig,
			Source:     flagDiffTarget,
			Include:    flagInclude,
			Exclude:    flagExclude,
		})
		if err != nil {
			return err
		}

		report := reconciler.Reconcile(srcRes.Schema, tgtRes.Schema)
		if flagDiffJSON {
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			if flagDiffStrict && report.HasDrift() {
				os.Exit(2)
			}
			return nil
		}

		log := newLogger()
		log.Banner(Version)
		log.Info("Comparing %s (%d tables) vs %s (%d tables)\n",
			report.SourceName, len(srcRes.Schema.Tables),
			report.TargetName, len(tgtRes.Schema.Tables))

		if !report.HasDrift() {
			log.Success("No schema drift detected between %s and %s.", report.SourceName, report.TargetName)
			return nil
		}

		log.Warn("%d schema differences found:", len(report.Issues))
		for _, issue := range report.Issues {
			fmt.Fprintf(log.Out, "  - [%s] %s\n", issue.Type, issue.Message)
		}

		var warns []schema.Warning
		warns = append(warns, srcRes.Schema.Warnings...)
		warns = append(warns, tgtRes.Schema.Warnings...)
		if len(warns) > 0 && flagVerbose {
			log.PrintWarnings(warns)
		}

		if flagDiffStrict {
			os.Exit(2)
		}
		return nil
	},
}

func init() {
	diffCmd.Flags().StringVar(&flagDiffSource, "source", "entities", "Primary schema source (entities or migrations)")
	diffCmd.Flags().StringVar(&flagDiffTarget, "target", "migrations", "Comparison target schema (migrations or entities)")
	diffCmd.Flags().BoolVar(&flagDiffStrict, "strict", false, "Exit with non-zero status code if drift is detected")
	diffCmd.Flags().BoolVar(&flagDiffJSON, "json", false, "Output diff report as JSON")
	rootCmd.AddCommand(diffCmd)
}
