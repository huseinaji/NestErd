package generator

import "github.com/nesterd/nester/internal/schema"

// Generator renders an intermediate schema.Schema into a specific diagram or interchange format.
type Generator interface {
	Format() string
	Extension() string
	Generate(s *schema.Schema) (string, error)
}
