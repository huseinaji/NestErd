package detector

import (
	"path/filepath"
	"testing"

	"github.com/nesterd/nester/internal/config"
)

func TestDetectFixtureProject(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "fixtures", "nestjs-ecommerce")
	res, err := Detect(fixtureDir, config.Default())
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}

	if res.ProjectName != "nestjs-ecommerce-sample" {
		t.Errorf("expected ProjectName nestjs-ecommerce-sample, got %q", res.ProjectName)
	}
	if !res.IsNestJS {
		t.Errorf("expected IsNestJS=true")
	}
	if !res.HasTSConfig {
		t.Errorf("expected HasTSConfig=true")
	}
	if !res.HasSequelize || !res.HasSequelizeTS || !res.HasSequelizeCLI {
		t.Errorf("expected Sequelize, sequelize-typescript, and sequelize-cli to be detected: %+v", res)
	}
	if res.Dialect != "postgres" {
		t.Errorf("expected dialect postgres, got %q", res.Dialect)
	}
	if len(res.MigrationFiles) != 3 {
		t.Errorf("expected 3 migration files, got %d (%v)", len(res.MigrationFiles), res.MigrationFiles)
	}
	if len(res.EntityFiles) != 8 {
		t.Errorf("expected 8 entity files, got %d (%v)", len(res.EntityFiles), res.EntityFiles)
	}
}
