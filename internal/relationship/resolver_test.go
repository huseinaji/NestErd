package relationship

import (
	"testing"

	"github.com/nesterd/nester/internal/schema"
)

func TestResolveDeduplicatesInverseAssociations(t *testing.T) {
	s := schema.NewSchema("test", "entities")
	s.UpsertTable(&schema.Table{
		Name:      "users",
		ModelName: "User",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, Nullable: false},
		},
	})
	s.UpsertTable(&schema.Table{
		Name:      "posts",
		ModelName: "Post",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, Nullable: false},
			{
				Name:       "author_id",
				Type:       "integer",
				Nullable:   false,
				References: &schema.ForeignKeyRef{Table: "users", Column: "id"},
			},
		},
	})

	raw := []RawAssociation{
		{
			Kind:         "HasMany",
			SourceTable:  "users",
			SourceModel:  "User",
			TargetTable:  "posts",
			TargetModel:  "Post",
			ForeignKey:   "author_id",
			PropertyName: "posts",
		},
		{
			Kind:         "BelongsTo",
			SourceTable:  "posts",
			SourceModel:  "Post",
			TargetTable:  "users",
			TargetModel:  "User",
			ForeignKey:   "author_id",
			PropertyName: "author",
		},
	}

	Resolve(s, raw)
	s.Normalize()

	if len(s.Relationships) != 1 {
		t.Fatalf("expected 1 deduplicated relationship, got %d (%+v)", len(s.Relationships), s.Relationships)
	}
	rel := s.Relationships[0]
	if rel.FromTable != "users" || rel.ToTable != "posts" || rel.ToColumn != "author_id" {
		t.Errorf("unexpected relationship endpoints: %+v", rel)
	}
	if rel.Optional {
		t.Errorf("expected non-nullable FK relationship (Optional=false)")
	}
}
