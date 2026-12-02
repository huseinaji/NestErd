package detector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/nesterd/nester/internal/config"
	"github.com/nesterd/nester/internal/filesystem"
	"github.com/nesterd/nester/internal/schema"
)

// DetectionResult summarizes what NestERD discovered in a target project.
type DetectionResult struct {
	RootDir              string           `json:"rootDir"`
	ProjectName          string           `json:"projectName"`
	IsNestJS             bool             `json:"isNestjs"`
	HasPackageJSON       bool             `json:"hasPackageJson"`
	HasTSConfig          bool             `json:"hasTsConfig"`
	HasSequelize         bool             `json:"hasSequelize"`
	HasSequelizeTS       bool             `json:"hasSequelizeTypescript"`
	HasSequelizeCLI      bool             `json:"hasSequelizeCli"`
	HasUmzug             bool             `json:"hasUmzug"`
	Dialect              string           `json:"dialect"`
	SequelizeConfigFiles []string         `json:"sequelizeConfigFiles,omitempty"`
	MigrationDirs        []string         `json:"migrationDirs,omitempty"`
	MigrationFiles       []string         `json:"migrationFiles,omitempty"`
	EntityDirs           []string         `json:"entityDirs,omitempty"`
	EntityFiles          []string         `json:"entityFiles,omitempty"`
	Warnings             []schema.Warning `json:"warnings,omitempty"`
}

type packageJSON struct {
	Name            string            `json:"name"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

// Detect inspects rootDir using optional overrides from cfg.
func Detect(rootDir string, cfg *config.Config) (*DetectionResult, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = config.Default()
	}

	res := &DetectionResult{
		RootDir:     absRoot,
		ProjectName: filepath.Base(absRoot),
		Dialect:     cfg.Dialect,
	}
	if res.Dialect == "" {
		res.Dialect = "unknown"
	}

	// 1. Inspect package.json
	pkgPath := filepath.Join(absRoot, "package.json")
	if data, err := os.ReadFile(pkgPath); err == nil {
		res.HasPackageJSON = true
		var pkg packageJSON
		if err := json.Unmarshal(data, &pkg); err != nil {
			res.Warnings = append(res.Warnings, schema.Warning{
				Code:     "DETECTOR_INVALID_PACKAGE_JSON",
				Severity: schema.SeverityWarn,
				File:     "package.json",
				Message:  "Failed to parse package.json: " + err.Error(),
			})
		} else {
			if pkg.Name != "" {
				res.ProjectName = pkg.Name
			}
			allDeps := mergeMaps(pkg.Dependencies, pkg.DevDependencies)
			if hasAnyDep(allDeps, "@nestjs/core", "@nestjs/common") {
				res.IsNestJS = true
			}
			if hasAnyDep(allDeps, "sequelize", "@nestjs/sequelize") {
				res.HasSequelize = true
			}
			if hasAnyDep(allDeps, "sequelize-typescript") {
				res.HasSequelizeTS = true
				res.HasSequelize = true
			}
			if hasAnyDep(allDeps, "sequelize-cli") {
				res.HasSequelizeCLI = true
			}
			if hasAnyDep(allDeps, "umzug") {
				res.HasUmzug = true
			}
			if res.Dialect == "unknown" || res.Dialect == "" {
				switch {
				case hasAnyDep(allDeps, "pg", "pg-hstore"):
					res.Dialect = "postgres"
				case hasAnyDep(allDeps, "mysql2", "mysql"):
					res.Dialect = "mysql"
				case hasAnyDep(allDeps, "mariadb"):
					res.Dialect = "mariadb"
				case hasAnyDep(allDeps, "sqlite3"):
					res.Dialect = "sqlite"
				}
			}
		}
	}

	// 2. Inspect tsconfig.json
	if filesystem.Exists(filepath.Join(absRoot, "tsconfig.json")) {
		res.HasTSConfig = true
	}

	// 3. Inspect Sequelize configuration files (.sequelizerc, config/config.json, etc.)
	seqConfigCandidates := []string{
		".sequelizerc",
		".sequelizerc.js",
		"config/config.json",
		"config/config.js",
		"config/database.json",
		"src/config/database.ts",
		"src/database/config.ts",
		"src/database/config.js",
	}
	var rcMigrationsPath, rcModelsPath string
	for _, rel := range seqConfigCandidates {
		full := filepath.Join(absRoot, rel)
		if filesystem.Exists(full) {
			res.SequelizeConfigFiles = append(res.SequelizeConfigFiles, rel)
			if strings.HasPrefix(rel, ".sequelizerc") {
				res.HasSequelizeCLI = true
				m, mod := parseSequelizeRC(full)
				if m != "" {
					rcMigrationsPath = m
				}
				if mod != "" {
					rcModelsPath = mod
				}
			}
		}
	}

	// 4. Discover migration directories and files
	migrationDirs := discoverMigrationDirs(absRoot, cfg, rcMigrationsPath)
	res.MigrationDirs = migrationDirs
	res.MigrationFiles = collectFiles(absRoot, migrationDirs, []string{".ts", ".js"}, cfg)

	// 5. Discover entity/model directories and files
	entityDirs, entityFiles := discoverEntities(absRoot, cfg, rcModelsPath, res.MigrationDirs)
	res.EntityDirs = entityDirs
	res.EntityFiles = entityFiles

	return res, nil
}

func discoverMigrationDirs(rootDir string, cfg *config.Config, rcPath string) []string {
	var candidates []string
	if cfg.Sources.Migrations != "" {
		candidates = append(candidates, cfg.Sources.Migrations)
	} else {
		if rcPath != "" {
			candidates = append(candidates, rcPath)
		}
		candidates = append(candidates,
			"src/database/migrations",
			"src/db/migrations",
			"src/migrations",
			"database/migrations",
			"db/migrations",
			"migrations",
		)
	}

	var found []string
	seen := make(map[string]struct{})
	for _, c := range candidates {
		full := c
		if !filepath.IsAbs(full) {
			full = filepath.Join(rootDir, c)
		}
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			rel, err := filepath.Rel(rootDir, full)
			if err != nil {
				rel = c
			}
			rel = filepath.ToSlash(rel)
			if _, ok := seen[rel]; !ok {
				seen[rel] = struct{}{}
				found = append(found, rel)
			}
		}
	}
	return found
}

func discoverEntities(rootDir string, cfg *config.Config, rcModelsPath string, migrationDirs []string) ([]string, []string) {
	if cfg.Sources.Entities != "" {
		files := collectFiles(rootDir, []string{cfg.Sources.Entities}, []string{".ts"}, cfg)
		relDir := filepath.ToSlash(cfg.Sources.Entities)
		return []string{relDir}, filterEntityFiles(files, false)
	}

	var dirs []string
	dirSet := make(map[string]struct{})
	fileSet := make(map[string]struct{})

	candidateDirs := []string{}
	if rcModelsPath != "" {
		candidateDirs = append(candidateDirs, rcModelsPath)
	}
	candidateDirs = append(candidateDirs,
		"src/database/models",
		"src/database/entities",
		"src/db/models",
		"src/db/entities",
		"src/models",
		"src/entities",
		"models",
		"entities",
	)

	for _, c := range candidateDirs {
		full := filepath.Join(rootDir, c)
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			rel := filepath.ToSlash(c)
			if _, ok := dirSet[rel]; !ok {
				dirSet[rel] = struct{}{}
				dirs = append(dirs, rel)
			}
			for _, f := range collectFiles(rootDir, []string{c}, []string{".ts"}, cfg) {
				if isLikelyEntityFile(f, true) {
					fileSet[f] = struct{}{}
				}
			}
		}
	}

	// Also scan src/ for feature-sliced NestJS entities/models (e.g. src/users/entities/user.entity.ts)
	srcDir := filepath.Join(rootDir, "src")
	if filesystem.Exists(srcDir) {
		excludes := append([]string{}, cfg.Exclude...)
		excludes = append(excludes, migrationDirs...)
		walkOpts := filesystem.WalkOptions{
			Extensions: []string{".ts"},
			Include:    cfg.Include,
			Exclude:    excludes,
		}
		if srcFiles, err := filesystem.FindFiles(rootDir, srcDir, walkOpts); err == nil {
			for _, f := range srcFiles {
				if isLikelyEntityFile(f, false) {
					fileSet[f] = struct{}{}
					if relDir, err := filepath.Rel(rootDir, filepath.Dir(f)); err == nil {
						sl := filepath.ToSlash(relDir)
						if _, ok := dirSet[sl]; !ok {
							dirSet[sl] = struct{}{}
							dirs = append(dirs, sl)
						}
					}
				}
			}
		}
	}

	files := make([]string, 0, len(fileSet))
	for f := range fileSet {
		files = append(files, f)
	}
	sort.Strings(files)
	sort.Strings(dirs)
	return dirs, files
}

func collectFiles(rootDir string, dirs []string, exts []string, cfg *config.Config) []string {
	var out []string
	seen := make(map[string]struct{})
	opts := filesystem.WalkOptions{
		Extensions: exts,
		Include:    cfg.Include,
		Exclude:    cfg.Exclude,
	}
	for _, d := range dirs {
		files, err := filesystem.FindFiles(rootDir, d, opts)
		if err != nil {
			continue
		}
		for _, f := range files {
			lower := strings.ToLower(filepath.Base(f))
			if strings.HasSuffix(lower, ".d.ts") ||
				strings.HasSuffix(lower, ".spec.ts") ||
				strings.HasSuffix(lower, ".test.ts") ||
				strings.HasSuffix(lower, ".spec.js") ||
				strings.HasSuffix(lower, ".test.js") ||
				lower == "index.ts" ||
				lower == "index.js" {
				continue
			}
			if _, ok := seen[f]; !ok {
				seen[f] = struct{}{}
				out = append(out, f)
			}
		}
	}
	sort.Strings(out)
	return out
}

func filterEntityFiles(files []string, allowGeneric bool) []string {
	var out []string
	for _, f := range files {
		if isLikelyEntityFile(f, allowGeneric) {
			out = append(out, f)
		}
	}
	return out
}

func isLikelyEntityFile(path string, insideKnownModelDir bool) bool {
	lower := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(lower, ".d.ts") ||
		strings.HasSuffix(lower, ".spec.ts") ||
		strings.HasSuffix(lower, ".test.ts") ||
		lower == "index.ts" {
		return false
	}
	if strings.HasSuffix(lower, ".model.ts") || strings.HasSuffix(lower, ".entity.ts") {
		return true
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	content := string(data)
	if strings.Contains(content, "@Table") && (strings.Contains(content, "sequelize-typescript") || strings.Contains(content, "Model")) {
		return true
	}
	if insideKnownModelDir && strings.Contains(content, "extends Model") {
		return true
	}
	return false
}

var sequelizercMigrationRe = regexp.MustCompile(`['"]migrations-path['"]\s*:\s*[^'"\n]*['"]([^'"]+)['"]`)
var sequelizercModelsRe = regexp.MustCompile(`['"]models-path['"]\s*:\s*[^'"\n]*['"]([^'"]+)['"]`)

func parseSequelizeRC(path string) (migrationsPath, modelsPath string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	src := string(data)
	if m := sequelizercMigrationRe.FindStringSubmatch(src); len(m) == 2 {
		migrationsPath = m[1]
	}
	if m := sequelizercModelsRe.FindStringSubmatch(src); len(m) == 2 {
		modelsPath = m[1]
	}
	return migrationsPath, modelsPath
}

func mergeMaps(a, b map[string]string) map[string]string {
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func hasAnyDep(deps map[string]string, names ...string) bool {
	for _, n := range names {
		if _, ok := deps[n]; ok {
			return true
		}
	}
	return false
}
