package cmd

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nesterd/nester/internal/config"
	"github.com/nesterd/nester/internal/detector"
)

var flagDetectJSON bool

var detectCmd = &cobra.Command{
	Use:   "detect",
	Short: "Detect NestJS, Sequelize configuration, migrations, and entity models",
	RunE: func(cmd *cobra.Command, args []string) error {
		absRoot, err := filepath.Abs(flagPath)
		if err != nil {
			return err
		}
		cfg, _, err := config.Load(absRoot, flagConfig)
		if err != nil {
			return err
		}
		cfg.Include = append(cfg.Include, flagInclude...)
		cfg.Exclude = append(cfg.Exclude, flagExclude...)

		det, err := detector.Detect(absRoot, cfg)
		if err != nil {
			return err
		}

		if flagDetectJSON {
			data, err := json.MarshalIndent(det, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		log := newLogger()
		log.Banner(Version)
		log.Info("Project: %s (%s)", det.ProjectName, det.RootDir)

		if det.IsNestJS {
			log.Success("NestJS project detected")
		} else {
			log.Warn("NestJS dependencies not found in package.json")
		}
		if det.HasTSConfig {
			log.Success("tsconfig.json detected")
		}
		if det.HasSequelizeTS {
			log.Success("sequelize-typescript detected")
		} else if det.HasSequelize {
			log.Success("Sequelize detected")
		}
		if det.HasSequelizeCLI {
			log.Success("Sequelize CLI detected")
		}
		if det.HasUmzug {
			log.Success("Umzug detected")
		}

		log.Success("%d migration files found", len(det.MigrationFiles))
		log.Success("%d entity models found", len(det.EntityFiles))

		if flagVerbose {
			for _, f := range det.MigrationFiles {
				log.Debug("migration: %s", f)
			}
			for _, f := range det.EntityFiles {
				log.Debug("entity: %s", f)
			}
		}
		log.PrintWarnings(det.Warnings)
		return nil
	},
}

func init() {
	detectCmd.Flags().BoolVar(&flagDetectJSON, "json", false, "Output detection result as JSON")
	rootCmd.AddCommand(detectCmd)
}
