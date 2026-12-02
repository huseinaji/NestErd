package mermaid

import (
	"strings"
	"testing"

	"github.com/nesterd/nester/internal/schema"
)

func TestMermaidGenerateDeterministic(t *testing.T) {
	s := schema.NewSchema("shop", "entities")
	s.UpsertTable(&schema.Table{
		Name: "users",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, AutoIncrement: true, Nullable: false},
			{Name: "email", Type: "varchar(255)", Unique: true, Nullable: false},
		},
	})
	s.UpsertTable(&schema.Table{
		Name: "orders",
		Columns: []*schema.Column{
			{Name: "id", Type: "uuid", PrimaryKey: true, Nullable: false},
			{Name: "total", Type: "decimal(10,2)", Nullable: false},
			{Name: "user_id", Type: "integer", Nullable: false, References: &schema.ForeignKeyRef{Table: "users", Column: "id"}},
		},
	})
	s.Relationships = append(s.Relationships, &schema.Relationship{
		FromTable:   "users",
		FromColumn:  "id",
		ToTable:     "orders",
		ToColumn:    "user_id",
		Cardinality: schema.CardinalityOneToMany,
		Label:       "orders",
	})
	s.Normalize()

	g := New()
	out1, err := g.Generate(s)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	out2, err := g.Generate(s)
	if err != nil {
		t.Fatalf("Generate 2 failed: %v", err)
	}
	if out1 != out2 {
		t.Errorf("Mermaid generator output is not deterministic")
	}

	checks := []string{
		"erDiagram",
		"integer id PK",
		"varchar(255) email UK",
		"decimal(10_2) total",
		`users ||--o{ orders : "orders"`,
	}
	for _, want := range checks {
		if !strings.Contains(out1, want) {
			t.Errorf("expected Mermaid output to contain %q\nOutput:\n%s", want, out1)
		}
	}
}
