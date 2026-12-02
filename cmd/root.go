package cmd

import (
	"github.com/spf13/cobra"

	"github.com/nesterd/nester/internal/logger"
)

// Version is overridden via -ldflags at release build time.
var Version = "0.1.0"

var (
	flagConfig  string
	flagVerbose bool
	flagInclude []string
	flagExclude []string
	flagPath    string
)

var rootCmd = &cobra.Command{
	Use:   "nester",
	Short: "NestERD — Automatic ERD generator for NestJS + Sequelize projects",
	Long: `NestERD (nester) inspects NestJS projects using Sequelize, sequelize-typescript,
and Sequelize CLI / Umzug migrations via TypeScript AST analysis to generate
Mermaid (.mmd), DBML (.dbml), and JSON database diagrams without modifying your project.`,
	SilenceUsage: true,
}

// Execute runs the root Cobra CLI command.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.Version = Version
	rootCmd.PersistentFlags().StringVar(&flagConfig, "config", "", "Path to .nesterdr.json configuration file")
	rootCmd.PersistentFlags().BoolVarP(&flagVerbose, "verbose", "v", false, "Enable verbose diagnostic output")
	rootCmd.PersistentFlags().StringSliceVar(&flagInclude, "include", nil, "Glob patterns of files to include")
	rootCmd.PersistentFlags().StringSliceVar(&flagExclude, "exclude", nil, "Glob patterns or directory names to exclude")
	rootCmd.PersistentFlags().StringVarP(&flagPath, "path", "p", ".", "Path to target NestJS project root")
}

func newLogger() *logger.Logger {
	return logger.New(flagVerbose)
}
