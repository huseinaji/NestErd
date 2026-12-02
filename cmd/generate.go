package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/nesterd/nester/internal/filesystem"
	"github.com/nesterd/nester/internal/generator"
	dbmlGen "github.com/nesterd/nester/internal/generator/dbml"
	jsonGen "github.com/nesterd/nester/internal/generator/json"
	mermaidGen "github.com/nesterd/nester/internal/generator/mermaid"
	"github.com/nesterd/nester/internal/logger"
	"github.com/nesterd/nester/internal/pipeline"
)

var (
	flagGenSource string
	flagGenFormat string
	flagGenOutput string
	flagGenWatch  bool
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Generate Mermaid (.mmd), DBML (.dbml), or JSON ERD files",
	Example: `  nester generate --source migrations --format mermaid
  nester generate --source entities --format dbml
  nester generate --source auto --format all --output ./docs/erd`,
	RunE: func(cmd *cobra.Command, args []string) error {
		log := newLogger()
		if err := runGenerate(log); err != nil {
			return err
		}
		if !flagGenWatch {
			return nil
		}

		log.Info("\nWatching for schema changes (press Ctrl+C to stop)...")
		return watchLoop(log)
	},
}

func runGenerate(log *logger.Logger) error {
	res, err := pipeline.Run(pipeline.Options{
		ProjectDir: flagPath,
		ConfigPath: flagConfig,
		Source:     flagGenSource,
		Include:    flagInclude,
		Exclude:    flagExclude,
	})
	if err != nil {
		return err
	}

	outDir := flagGenOutput
	if outDir == "" {
		outDir = res.Config.Output.Directory
	}
	if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(res.Detection.RootDir, outDir)
	}

	formats := resolveFormats(flagGenFormat, res.Config.Output.Formats)
	gens, err := buildGenerators(formats)
	if err != nil {
		return err
	}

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

	fmt.Fprintln(log.Out, "\nSchema analysis completed.")
	fmt.Fprintln(log.Out, "\nGenerated:")

	for _, g := range gens {
		content, err := g.Generate(res.Schema)
		if err != nil {
			return err
		}
		outPath := filepath.Join(outDir, "database"+g.Extension())
		if err := filesystem.WriteOutputFile(outPath, content); err != nil {
			return err
		}
		dispPath := outPath
		if rel, err := filepath.Rel(res.Detection.RootDir, outPath); err == nil && !strings.HasPrefix(rel, "..") {
			dispPath = filepath.ToSlash(rel)
		}
		fmt.Fprintf(log.Out, "  %s\n", dispPath)
	}

	log.PrintWarnings(res.Schema.Warnings)
	return nil
}

func resolveFormats(flagFmt string, configFormats []string) []string {
	if flagFmt == "" {
		if len(configFormats) > 0 {
			return configFormats
		}
		return []string{"mermaid", "dbml"}
	}
	lower := strings.ToLower(strings.TrimSpace(flagFmt))
	if lower == "all" {
		return []string{"mermaid", "dbml", "json"}
	}
	parts := strings.Split(lower, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func buildGenerators(formats []string) ([]generator.Generator, error) {
	seen := make(map[string]struct{})
	var gens []generator.Generator
	for _, f := range formats {
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		switch f {
		case "mermaid", "mmd":
			gens = append(gens, mermaidGen.New())
		case "dbml":
			gens = append(gens, dbmlGen.New())
		case "json":
			gens = append(gens, jsonGen.New())
		default:
			return nil, fmt.Errorf("unsupported format %q (supported: mermaid, dbml, json, all)", f)
		}
	}
	return gens, nil
}

func watchLoop(log *logger.Logger) error {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	prevStamp := snapshotMtimes(flagPath)
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-sigCh:
			fmt.Fprintln(log.Out, "\nWatch stopped.")
			return nil
		case <-ticker.C:
			nextStamp := snapshotMtimes(flagPath)
			if nextStamp != prevStamp {
				prevStamp = nextStamp
				fmt.Fprintln(log.Out, "\nChange detected, regenerating...")
				if err := runGenerate(log); err != nil {
					log.Error("Regeneration failed: %v", err)
				}
			}
		}
	}
}

func snapshotMtimes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || name == ".git" || name == "dist" || name == "docs" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(d.Name())
		if ext == ".ts" || ext == ".js" || d.Name() == ".nesterdr.json" {
			if info, err := d.Info(); err == nil {
				total += info.ModTime().UnixNano()
			}
		}
		return nil
	})
	return total
}

func init() {
	generateCmd.Flags().StringVar(&flagGenSource, "source", "auto", "Schema source: auto, entities, migrations, or database")
	generateCmd.Flags().StringVar(&flagGenFormat, "format", "", "Output format(s): mermaid, dbml, json, or all")
	generateCmd.Flags().StringVarP(&flagGenOutput, "output", "o", "", "Output directory for generated ERD files")
	generateCmd.Flags().BoolVarP(&flagGenWatch, "watch", "w", false, "Watch project files and regenerate on changes")
	rootCmd.AddCommand(generateCmd)
}
