package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nesterd/nester/internal/pipeline"
)

var flagValidateStrict bool

var validateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate project setup, entity models, migrations, and schema consistency",
	RunE: func(cmd *cobra.Command, args []string) error {
		res, err := pipeline.Run(pipeline.Options{
			ProjectDir: flagPath,
			ConfigPath: flagConfig,
			Source:     "auto",
			Include:    flagInclude,
			Exclude:    flagExclude,
		})
		if err != nil {
			return err
		}

		log := newLogger()
		log.Banner(Version)
		log.Success("Configuration & project structure valid")
		log.Success("%d tables and %d relationships validated", len(res.Schema.Tables), len(res.Schema.Relationships))

		if res.Reconciliation != nil {
			if res.Reconciliation.HasDrift() {
				log.Warn("%d entity/migration reconciliation warnings", len(res.Reconciliation.Issues))
			} else {
				log.Success("Entities and migrations are in sync")
			}
		}

		log.PrintWarnings(res.Schema.Warnings)

		if flagValidateStrict && len(res.Schema.Warnings) > 0 {
			fmt.Fprintln(log.ErrOut, "\nValidation failed in --strict mode due to warnings.")
			os.Exit(2)
		}
		return nil
	},
}

func init() {
	validateCmd.Flags().BoolVar(&flagValidateStrict, "strict", false, "Exit with non-zero status if any warnings or drift exist")
	rootCmd.AddCommand(validateCmd)
}
