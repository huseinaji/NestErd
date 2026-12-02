package reconciler

import (
	"testing"

	"github.com/nesterd/nester/internal/schema"
)

func TestReconcileDetectsDrift(t *testing.T) {
	entities := schema.NewSchema("app", "entities")
	entities.UpsertTable(&schema.Table{
		Name: "users",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, Nullable: false},
			{Name: "email", Type: "varchar(255)", Nullable: false},
			{Name: "nickname", Type: "varchar(50)", Nullable: true},
		},
	})

	migrations := schema.NewSchema("app", "migrations")
	migrations.UpsertTable(&schema.Table{
		Name: "users",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, Nullable: false},
			{Name: "email", Type: "text", Nullable: false},
		},
	})
	migrations.UpsertTable(&schema.Table{
		Name: "audit_logs",
		Columns: []*schema.Column{
			{Name: "id", Type: "integer", PrimaryKey: true, Nullable: false},
		},
	})

	report := Reconcile(entities, migrations)
	if !report.HasDrift() {
		t.Fatalf("expected drift to be reported")
	}

	found := map[IssueType]bool{}
	for _, issue := range report.Issues {
		found[issue.Type] = true
	}

	if !found[IssueMissingTableInSource] {
		t.Errorf("expected %s for audit_logs", IssueMissingTableInSource)
	}
	if !found[IssueMissingColumnInTarget] {
		t.Errorf("expected %s for users.nickname", IssueMissingColumnInTarget)
	}
	if !found[IssueTypeMismatch] {
		t.Errorf("expected %s for users.email", IssueTypeMismatch)
	}
}
