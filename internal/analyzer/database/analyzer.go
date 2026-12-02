package database

import (
	"fmt"

	"github.com/nesterd/nester/internal/config"
	"github.com/nesterd/nester/internal/schema"
)

// Introspector defines the read-only SQL schema introspection boundary (Phase 3).
// Implementations must only query INFORMATION_SCHEMA / pg_catalog without mutating data.
type Introspector interface {
	Introspect(cfg *config.DatabaseConfig) (*schema.Schema, error)
}

// UnsupportedError explains that live database introspection is scheduled for Phase 3.
func Introspect(cfg *config.DatabaseConfig) (*schema.Schema, error) {
	if cfg == nil || cfg.Dialect == "" {
		return nil, fmt.Errorf("database introspection requires dialect and read-only connection settings in .nesterdr.json (Phase 3 feature; use --source auto, entities, or migrations for static analysis)")
	}
	return nil, fmt.Errorf("live read-only database introspection for dialect %q is planned for Phase 3; use --source entities, --source migrations, or --source auto", cfg.Dialect)
}
