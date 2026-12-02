package pipeline

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nesterd/nester/internal/analyzer/database"
	"github.com/nesterd/nester/internal/analyzer/entity"
	"github.com/nesterd/nester/internal/analyzer/migration"
	"github.com/nesterd/nester/internal/config"
	"github.com/nesterd/nester/internal/detector"
	"github.com/nesterd/nester/internal/reconciler"
	"github.com/nesterd/nester/internal/schema"
)

// Options controls project detection and schema analysis.
type Options struct {
	ProjectDir string
	ConfigPath string
	Source     string // auto, entities, migrations, database
	Include    []string
	Exclude    []string
}

// Result contains the detected project metadata, analyzed schema, and optional drift report.
type Result struct {
	Config          *config.Config
	ConfigFound     bool
	Detection       *detector.DetectionResult
	Schema          *schema.Schema
	EntitySchema    *schema.Schema
	MigrationSchema *schema.Schema
	Reconciliation  *reconciler.Report
}

// Run executes detection, source parsing, relationship resolution, and optional reconciliation.
func Run(opts Options) (*Result, error) {
	projectDir := opts.ProjectDir
	if projectDir == "" {
		projectDir = "."
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}

	cfg, cfgFound, err := config.Load(absDir, opts.ConfigPath)
	if err != nil {
		return nil, err
	}
	if len(opts.Include) > 0 {
		cfg.Include = append(cfg.Include, opts.Include...)
	}
	if len(opts.Exclude) > 0 {
		cfg.Exclude = append(cfg.Exclude, opts.Exclude...)
	}

	det, err := detector.Detect(absDir, cfg)
	if err != nil {
		return nil, err
	}

	source := strings.ToLower(strings.TrimSpace(opts.Source))
	if source == "" {
		source = "auto"
	}

	res := &Result{
		Config:      cfg,
		ConfigFound: cfgFound,
		Detection:   det,
	}

	switch source {
	case "database":
		s, err := database.Introspect(cfg.Database)
		if err != nil {
			return nil, err
		}
		res.Schema = s
	case "entities":
		if len(det.EntityFiles) == 0 {
			return nil, fmt.Errorf("no Sequelize entity/model files found in %s (use --config or .nesterdr.json to specify sources.entities)", absDir)
		}
		es, err := entity.NewAnalyzer(det.RootDir).Analyze(det.ProjectName, det.EntityFiles)
		if err != nil {
			return nil, err
		}
		es.Dialect = det.Dialect
		res.EntitySchema = es
		res.Schema = es
	case "migrations":
		if len(det.MigrationFiles) == 0 {
			return nil, fmt.Errorf("no Sequelize migration files found in %s (use --config or .nesterdr.json to specify sources.migrations)", absDir)
		}
		ms, err := migration.NewAnalyzer(det.RootDir).Analyze(det.ProjectName, det.MigrationFiles)
		if err != nil {
			return nil, err
		}
		ms.Dialect = det.Dialect
		res.MigrationSchema = ms
		res.Schema = ms
	case "auto":
		if len(det.EntityFiles) > 0 {
			es, err := entity.NewAnalyzer(det.RootDir).Analyze(det.ProjectName, det.EntityFiles)
			if err != nil {
				return nil, err
			}
			es.Dialect = det.Dialect
			res.EntitySchema = es
		}
		if len(det.MigrationFiles) > 0 {
			ms, err := migration.NewAnalyzer(det.RootDir).Analyze(det.ProjectName, det.MigrationFiles)
			if err != nil {
				return nil, err
			}
			ms.Dialect = det.Dialect
			res.MigrationSchema = ms
		}

		switch {
		case res.EntitySchema != nil && res.MigrationSchema != nil:
			res.Schema = res.EntitySchema
			report := reconciler.Reconcile(res.EntitySchema, res.MigrationSchema)
			res.Reconciliation = report
			res.Schema.Warnings = append(res.Schema.Warnings, res.MigrationSchema.Warnings...)
			res.Schema.Warnings = append(res.Schema.Warnings, report.ToWarnings()...)
			res.Schema.Normalize()
		case res.EntitySchema != nil:
			res.Schema = res.EntitySchema
		case res.MigrationSchema != nil:
			res.Schema = res.MigrationSchema
		default:
			return nil, fmt.Errorf("no entity models or migration files discovered in %s", absDir)
		}
	default:
		return nil, fmt.Errorf("unsupported source %q (expected auto, entities, migrations, or database)", source)
	}

	res.Schema.Warnings = append(det.Warnings, res.Schema.Warnings...)
	res.Schema.Normalize()
	return res, nil
}
