package filesystem

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// WalkOptions controls deterministic file discovery.
type WalkOptions struct {
	Extensions []string
	Include    []string
	Exclude    []string
}

// FindFiles walks dir and returns sorted matching file paths relative to rootDir (or absolute if rootDir is empty).
func FindFiles(rootDir, targetDir string, opts WalkOptions) ([]string, error) {
	absTarget := targetDir
	if !filepath.IsAbs(absTarget) && rootDir != "" {
		absTarget = filepath.Join(rootDir, targetDir)
	}

	info, err := os.Stat(absTarget)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{absTarget}, nil
	}

	extSet := make(map[string]struct{}, len(opts.Extensions))
	for _, ext := range opts.Extensions {
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		extSet[strings.ToLower(ext)] = struct{}{}
	}

	var files []string
	err = filepath.WalkDir(absTarget, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		rel := path
		if rootDir != "" {
			if r, relErr := filepath.Rel(rootDir, path); relErr == nil {
				rel = r
			}
		}
		relSlash := filepath.ToSlash(rel)

		if d.IsDir() {
			if shouldExclude(d.Name(), relSlash, opts.Exclude) {
				return filepath.SkipDir
			}
			return nil
		}

		if shouldExclude(d.Name(), relSlash, opts.Exclude) {
			return nil
		}

		if len(extSet) > 0 {
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if _, ok := extSet[ext]; !ok {
				return nil
			}
		}

		if len(opts.Include) > 0 && !matchesAny(d.Name(), relSlash, opts.Include) {
			return nil
		}

		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(files)
	return files, nil
}

func shouldExclude(name, relPath string, patterns []string) bool {
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if name == p || strings.Contains(relPath, "/"+p+"/") || strings.HasPrefix(relPath, p+"/") {
			return true
		}
		if matched, _ := filepath.Match(p, name); matched {
			return true
		}
		if matched, _ := filepath.Match(p, relPath); matched {
			return true
		}
	}
	return false
}

func matchesAny(name, relPath string, patterns []string) bool {
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if matched, _ := filepath.Match(p, name); matched {
			return true
		}
		if matched, _ := filepath.Match(p, relPath); matched {
			return true
		}
		if strings.Contains(relPath, p) {
			return true
		}
	}
	return false
}

// WriteOutputFile safely creates parent directories and writes generated ERD output.
func WriteOutputFile(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", dir, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write output file %s: %w", path, err)
	}
	return nil
}

// Exists reports whether a file or directory exists.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
