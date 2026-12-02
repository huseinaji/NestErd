package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	jsonGen "github.com/nesterd/nester/internal/generator/json"
	"github.com/nesterd/nester/internal/pipeline"
)

var (
	flagAnalyzeSource string
	flagAnalyzeJSON   bool
)

var analyzeCmd = &cobra.Command{
	Use:   "analyze",
	Short: "Analyze entities and migrations and inspect discovered tables & relationships",
	RunE: func(cmd *cobra.Command, args []string) error {
		res, err := pipeline.Run(pipeline.Options{
			ProjectDir: flagPath,
			ConfigPath: flagConfig,
			Source:     flagAnalyzeSource,
			Include:    flagInclude,
			Exclude:    flagExclude,
		})
		if err != nil {
			return err
		}

		if flagAnalyzeJSON {
			out, err := jsonGen.New().Generate(res.Schema)
			if err != nil {
				return err
			}
			fmt.Print(out)
			return nil
		}

		log := newLogger()
		log.Banner(Version)
		if res.Detection.IsNestJS {
			log.Success("NestJS project detected")
		}
		if res.Detection.HasSequelize {
			log.Success("Sequelize detected")
		}
		log.Success("%d migration files found", len(res.Detection.MigrationFiles))
		log.Success("%d entity models found", len(res.Detection.EntityFiles))
		log.Success("%d tables discovered", len(res.Schema.Tables))
		log.Success("%d relationships discovered", len(res.Schema.Relationships))

		if flagVerbose {
			fmt.Println("\nTables:")
			for _, t := range res.Schema.Tables {
				fmt.Printf("  - %s (%d columns)\n", t.Name, len(t.Columns))
			}
			fmt.Println("\nRelationships:")
			for _, r := range res.Schema.Relationships {
				fmt.Printf("  - %s.%s -> %s.%s (%s)\n", r.FromTable, r.FromColumn, r.ToTable, r.ToColumn, r.Cardinality)
			}
		}

		log.PrintWarnings(res.Schema.Warnings)
		return nil
	},
}

func init() {
	analyzeCmd.Flags().StringVar(&flagAnalyzeSource, "source", "auto", "Schema source: auto, entities, migrations, or database")
	analyzeCmd.Flags().BoolVar(&flagAnalyzeJSON, "json", false, "Output intermediate schema representation as JSON")
	rootCmd.AddCommand(analyzeCmd)
}
