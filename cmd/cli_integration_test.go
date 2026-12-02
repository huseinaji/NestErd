package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nesterd/nester/internal/pipeline"
)

func TestEndToEndFixtureGeneration(t *testing.T) {
	fixtureDir := filepath.Join("..", "fixtures", "nestjs-ecommerce")
	outDir := t.TempDir()

	flagPath = fixtureDir
	flagConfig = ""
	flagInclude = nil
	flagExclude = nil
	flagVerbose = false
	flagGenSource = "auto"
	flagGenFormat = "all"
	flagGenOutput = outDir
	flagGenWatch = false

	log := newLogger()
	if err := runGenerate(log); err != nil {
		t.Fatalf("runGenerate failed: %v", err)
	}

	mmdPath := filepath.Join(outDir, "database.mmd")
	dbmlPath := filepath.Join(outDir, "database.dbml")
	jsonPath := filepath.Join(outDir, "database.json")

	for _, p := range []string{mmdPath, dbmlPath, jsonPath} {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("expected generated file %s: %v", p, err)
		}
		if len(strings.TrimSpace(string(data))) == 0 {
			t.Errorf("generated file %s is empty", p)
		}
	}

	// Verify entity-only and migration-only pipelines both succeed cleanly.
	entRes, err := pipeline.Run(pipeline.Options{ProjectDir: fixtureDir, Source: "entities"})
	if err != nil {
		t.Fatalf("entities pipeline failed: %v", err)
	}
	migRes, err := pipeline.Run(pipeline.Options{ProjectDir: fixtureDir, Source: "migrations"})
	if err != nil {
		t.Fatalf("migrations pipeline failed: %v", err)
	}
	if len(entRes.Schema.Tables) != 8 || len(migRes.Schema.Tables) != 8 {
		t.Errorf("expected 8 tables from both sources, got entities=%d migrations=%d", len(entRes.Schema.Tables), len(migRes.Schema.Tables))
	}
}
