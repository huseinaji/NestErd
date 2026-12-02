package dbml

import (
	"fmt"
	"strings"

	"github.com/nesterd/nester/internal/schema"
)

// Generator renders schema.Schema into DBML (.dbml) syntax.
type Generator struct{}

func New() *Generator {
	return &Generator{}
}

func (g *Generator) Format() string    { return "dbml" }
func (g *Generator) Extension() string { return ".dbml" }

// Generate produces deterministic DBML output compatible with dbdiagram.io and dbdocs.
func (g *Generator) Generate(s *schema.Schema) (string, error) {
	if s == nil {
		return "", fmt.Errorf("cannot generate DBML from nil schema")
	}

	var b strings.Builder

	if s.Name != "" {
		fmt.Fprintf(&b, "Project %s {\n", quoteIfNeeded(s.Name))
		if s.Dialect != "" && s.Dialect != "unknown" {
			fmt.Fprintf(&b, "  database_type: '%s'\n", dbmlDatabaseType(s.Dialect))
		}
		b.WriteString("}\n\n")
	}

	for i, tbl := range s.Tables {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "Table %s {\n", quoteIfNeeded(tbl.Name))

		pkCols := tbl.PrimaryKeyColumns()
		compositePK := len(pkCols) > 1

		for _, col := range tbl.Columns {
			attrs := formatColumnAttrs(col, compositePK)
			line := fmt.Sprintf("  %s %s", quoteIfNeeded(col.Name), formatDBMLType(col.Type))
			if attrs != "" {
				line += " [" + attrs + "]"
			}
			b.WriteString(line + "\n")
		}

		if compositePK || len(tbl.Indexes) > 0 {
			b.WriteString("\n  Indexes {\n")
			if compositePK {
				fmt.Fprintf(&b, "    (%s) [pk]\n", strings.Join(pkCols, ", "))
			}
			for _, idx := range tbl.Indexes {
				var idxAttrs []string
				if idx.Name != "" {
					idxAttrs = append(idxAttrs, fmt.Sprintf("name: '%s'", idx.Name))
				}
				if idx.Unique {
					idxAttrs = append(idxAttrs, "unique")
				}
				if idx.Type != "" {
					idxAttrs = append(idxAttrs, fmt.Sprintf("type: %s", strings.ToLower(idx.Type)))
				}
				colExpr := idx.Columns[0]
				if len(idx.Columns) > 1 {
					colExpr = "(" + strings.Join(idx.Columns, ", ") + ")"
				}
				if len(idxAttrs) > 0 {
					fmt.Fprintf(&b, "    %s [%s]\n", colExpr, strings.Join(idxAttrs, ", "))
				} else {
					fmt.Fprintf(&b, "    %s\n", colExpr)
				}
			}
			b.WriteString("  }\n")
		}

		if tbl.Comment != "" {
			fmt.Fprintf(&b, "\n  Note: '%s'\n", escapeSingleQuotes(tbl.Comment))
		}
		b.WriteString("}\n")
	}

	if len(s.Relationships) > 0 {
		b.WriteByte('\n')
		for _, rel := range s.Relationships {
			b.WriteString(formatRef(rel) + "\n")
		}
	}

	return b.String(), nil
}

func formatColumnAttrs(col *schema.Column, compositePK bool) string {
	var attrs []string
	if col.PrimaryKey && !compositePK {
		attrs = append(attrs, "pk")
	}
	if col.AutoIncrement {
		attrs = append(attrs, "increment")
	}
	if !col.Nullable {
		attrs = append(attrs, "not null")
	} else {
		attrs = append(attrs, "null")
	}
	if col.Unique && !col.PrimaryKey {
		attrs = append(attrs, "unique")
	}
	if col.DefaultValue != "" {
		attrs = append(attrs, "default: "+formatDBMLDefault(col.DefaultValue))
	}
	if col.Comment != "" {
		attrs = append(attrs, fmt.Sprintf("note: '%s'", escapeSingleQuotes(col.Comment)))
	}
	return strings.Join(attrs, ", ")
}

func formatRef(rel *schema.Relationship) string {
	var op string
	switch rel.Cardinality {
	case schema.CardinalityOneToOne:
		op = "-"
	case schema.CardinalityManyToMany:
		op = "<>"
	default:
		op = ">"
	}

	var opts []string
	if rel.OnDelete != "" {
		opts = append(opts, "delete: "+strings.ToLower(rel.OnDelete))
	}
	if rel.OnUpdate != "" {
		opts = append(opts, "update: "+strings.ToLower(rel.OnUpdate))
	}

	left := fmt.Sprintf("%s.%s", quoteIfNeeded(rel.ToTable), quoteIfNeeded(rel.ToColumn))
	right := fmt.Sprintf("%s.%s", quoteIfNeeded(rel.FromTable), quoteIfNeeded(rel.FromColumn))
	if rel.Cardinality == schema.CardinalityManyToMany {
		left = fmt.Sprintf("%s.%s", quoteIfNeeded(rel.FromTable), quoteIfNeeded(rel.FromColumn))
		right = fmt.Sprintf("%s.%s", quoteIfNeeded(rel.ToTable), quoteIfNeeded(rel.ToColumn))
	}

	if len(opts) > 0 {
		return fmt.Sprintf("Ref: %s %s %s [%s]", left, op, right, strings.Join(opts, ", "))
	}
	return fmt.Sprintf("Ref: %s %s %s", left, op, right)
}

func formatDBMLType(t string) string {
	if t == "" {
		return "varchar"
	}
	return strings.ReplaceAll(t, " ", "_")
}

func formatDBMLDefault(val string) string {
	v := strings.TrimSpace(val)
	lower := strings.ToLower(v)
	if lower == "true" || lower == "false" || lower == "null" {
		return lower
	}
	if isNumeric(v) {
		return v
	}
	if (strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'")) ||
		(strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`)) {
		unq := v[1 : len(v)-1]
		return fmt.Sprintf("'%s'", escapeSingleQuotes(unq))
	}
	if strings.Contains(v, "(") || strings.Contains(v, ".") {
		return fmt.Sprintf("`%s`", strings.ReplaceAll(v, "`", ""))
	}
	return fmt.Sprintf("'%s'", escapeSingleQuotes(v))
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	dots := 0
	for i, r := range s {
		if r == '-' && i == 0 {
			continue
		}
		if r == '.' {
			dots++
			if dots > 1 {
				return false
			}
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func dbmlDatabaseType(dialect string) string {
	switch strings.ToLower(dialect) {
	case "postgres", "postgresql":
		return "PostgreSQL"
	case "mysql":
		return "MySQL"
	case "mariadb":
		return "MariaDB"
	case "sqlite":
		return "SQLite"
	default:
		return dialect
	}
}

func quoteIfNeeded(ident string) string {
	for _, r := range ident {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return fmt.Sprintf("%q", ident)
		}
	}
	return ident
}

func escapeSingleQuotes(s string) string {
	return strings.ReplaceAll(s, "'", "\\'")
}
