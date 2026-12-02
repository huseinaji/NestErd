package dbml

import (
	"strings"
	"testing"

	"github.com/nesterd/nester/internal/schema"
)

func TestDBMLGenerateCompositePKAndRefs(t *testing.T) {
	s := schema.NewSchema("shop", "entities")
	s.Dialect = "postgres"
	s.UpsertTable(&schema.Table{
		Name: "users",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, AutoIncrement: true, Nullable: false},
		},
	})
	s.UpsertTable(&schema.Table{
		Name: "user_roles",
		Columns: []*schema.Column{
			{Name: "user_id", Type: "integer", PrimaryKey: true, Nullable: false},
			{Name: "role_id", Type: "integer", PrimaryKey: true, Nullable: false},
		},
	})
	s.Relationships = append(s.Relationships, &schema.Relationship{
		FromTable:   "users",
		FromColumn:  "id",
		ToTable:     "user_roles",
		ToColumn:    "user_id",
		Cardinality: schema.CardinalityOneToMany,
		OnDelete:    "CASCADE",
	})
	s.Normalize()

	out, err := New().Generate(s)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	checks := []string{
		"database_type: 'PostgreSQL'",
		"Table users {",
		"id integer [pk, increment, not null]",
		"(user_id, role_id) [pk]",
		"Ref: user_roles.user_id > users.id [delete: cascade]",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("expected DBML output to contain %q\nOutput:\n%s", want, out)
		}
	}
}
