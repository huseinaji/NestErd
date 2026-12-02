package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeFixtureMigrations(t *testing.T) {
	root := filepath.Join("..", "..", "..", "fixtures", "nestjs-ecommerce")
	migDir := filepath.Join(root, "src", "database", "migrations")
	entries, err := os.ReadDir(migDir)
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(migDir, e.Name()))
		}
	}

	s, err := NewAnalyzer(root).Analyze("ecommerce", files)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if len(s.Tables) != 8 {
		t.Fatalf("expected 8 tables from migrations, got %d", len(s.Tables))
	}

	orders := s.FindTable("orders")
	if orders == nil {
		t.Fatalf("expected orders table")
	}
	if orders.FindColumn("user_ref_id") != nil {
		t.Errorf("expected user_ref_id to be renamed to customer_id")
	}
	if orders.FindColumn("customer_id") == nil {
		t.Errorf("expected customer_id after renameColumn")
	}
	if orders.FindColumn("tracking_code") == nil {
		t.Errorf("expected tracking_code after addColumn")
	}
	if len(orders.Constraints) != 1 || orders.Constraints[0].Name != "fk_orders_customer_id" {
		t.Errorf("expected fk_orders_customer_id constraint, got %+v", orders.Constraints)
	}

	// Verify raw SQL warning is surfaced
	hasRawWarn := false
	for _, w := range s.Warnings {
		if w.Code == "MIGRATION_RAW_SQL" {
			hasRawWarn = true
		}
	}
	if !hasRawWarn {
		t.Errorf("expected MIGRATION_RAW_SQL warning, got %+v", s.Warnings)
	}
}

func TestAnalyzeDynamicAndMalformedMigrations(t *testing.T) {
	tmp := t.TempDir()
	dynFile := filepath.Join(tmp, "001_dynamic.js")
	badFile := filepath.Join(tmp, "002_malformed.ts")

	dynSrc := `
module.exports = {
  async up(qi, Sequelize) {
    await qi.createTable('accounts', {
      id: { type: Sequelize.INTEGER, primaryKey: true },
      name: { type: Sequelize.STRING(50), allowNull: false }
    });
    for (const tbl of ['a', 'b']) {
      await qi.addColumn(tbl, 'tenant_id', { type: Sequelize.UUID });
    }
    await qi.renameTable('accounts', 'tenants');
    await qi.removeColumn('tenants', 'name');
  }
};
`
	badSrc := `export async function up(queryInterface { broken syntax`

	if err := os.WriteFile(dynFile, []byte(dynSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badFile, []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := NewAnalyzer(tmp).Analyze("test", []string{dynFile, badFile})
	if err != nil {
		t.Fatalf("Analyze should handle malformed files gracefully, got error: %v", err)
	}

	if s.FindTable("tenants") == nil {
		t.Errorf("expected accounts to be renamed to tenants")
	}
	if s.FindTable("tenants").FindColumn("name") != nil {
		t.Errorf("expected name column to be removed by removeColumn")
	}

	hasLoopWarn := false
	hasSyntaxWarn := false
	for _, w := range s.Warnings {
		if w.Code == "MIGRATION_DYNAMIC_LOOP" {
			hasLoopWarn = true
		}
		if w.Code == "MIGRATION_SYNTAX_ERROR" {
			hasSyntaxWarn = true
		}
	}
	if !hasLoopWarn {
		t.Errorf("expected MIGRATION_DYNAMIC_LOOP warning")
	}
	if !hasSyntaxWarn {
		t.Errorf("expected MIGRATION_SYNTAX_ERROR warning for malformed file")
	}
}
