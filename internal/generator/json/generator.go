package json

import (
	encjson "encoding/json"
	"fmt"

	"github.com/nesterd/nester/internal/schema"
)

// Generator renders schema.Schema as deterministic indented JSON.
type Generator struct{}

func New() *Generator {
	return &Generator{}
}

func (g *Generator) Format() string    { return "json" }
func (g *Generator) Extension() string { return ".json" }

func (g *Generator) Generate(s *schema.Schema) (string, error) {
	if s == nil {
		return "", fmt.Errorf("cannot generate JSON from nil schema")
	}
	data, err := encjson.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal schema IR to JSON: %w", err)
	}
	return string(data) + "\n", nil
}
