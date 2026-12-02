package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nesterd/nester/internal/config"
	"github.com/nesterd/nester/internal/detector"
	"github.com/nesterd/nester/internal/filesystem"
)

var flagInitForce bool

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a .nesterdr.json configuration file in the target project",
	RunE: func(cmd *cobra.Command, args []string) error {
		log := newLogger()
		log.Banner(Version)

		absRoot, err := filepath.Abs(flagPath)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(absRoot, config.DefaultConfigFile)
		if filesystem.Exists(targetPath) && !flagInitForce {
			return fmt.Errorf("%s already exists (pass --force to overwrite)", targetPath)
		}

		cfg := config.Default()
		det, err := detector.Detect(absRoot, cfg)
		if err != nil {
			return err
		}

		if det.Dialect != "" && det.Dialect != "unknown" {
			cfg.Dialect = det.Dialect
		}
		if len(det.MigrationDirs) > 0 {
			cfg.Sources.Migrations = "./" + det.MigrationDirs[0]
		}
		if len(det.EntityDirs) > 0 {
			cfg.Sources.Entities = "./" + det.EntityDirs[0]
		}

		if err := config.Save(targetPath, cfg); err != nil {
			return err
		}

		log.Success("Created %s", targetPath)
		if cfg.Sources.Entities != "" {
			log.Info("Entities source:   %s", cfg.Sources.Entities)
		}
		if cfg.Sources.Migrations != "" {
			log.Info("Migrations source: %s", cfg.Sources.Migrations)
		}
		log.Info("Output directory:  %s", cfg.Output.Directory)
		return nil
	},
}

func init() {
	initCmd.Flags().BoolVar(&flagInitForce, "force", false, "Overwrite existing .nesterdr.json")
	rootCmd.AddCommand(initCmd)
}
