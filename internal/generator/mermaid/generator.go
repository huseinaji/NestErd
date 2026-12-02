package mermaid

import (
	"fmt"
	"strings"

	"github.com/nesterd/nester/internal/schema"
)

// Generator renders schema.Schema into Mermaid erDiagram syntax (.mmd).
type Generator struct{}

func New() *Generator {
	return &Generator{}
}

func (g *Generator) Format() string    { return "mermaid" }
func (g *Generator) Extension() string { return ".mmd" }

// Generate produces deterministic Mermaid erDiagram output.
func (g *Generator) Generate(s *schema.Schema) (string, error) {
	if s == nil {
		return "", fmt.Errorf("cannot generate Mermaid diagram from nil schema")
	}

	var b strings.Builder
	b.WriteString("erDiagram\n")

	for i, tbl := range s.Tables {
		if i > 0 {
			b.WriteByte('\n')
		}
		tblID := sanitizeIdentifier(tbl.Name)
		fmt.Fprintf(&b, "    %s {\n", tblID)

		for _, col := range tbl.Columns {
			colType := sanitizeMermaidType(col.Type)
			colName := sanitizeIdentifier(col.Name)
			keys := columnKeys(col)
			comment := columnComment(col)

			line := fmt.Sprintf("        %s %s", colType, colName)
			if keys != "" {
				line += " " + keys
			}
			if comment != "" {
				line += fmt.Sprintf(" %q", comment)
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("    }\n")
	}

	if len(s.Relationships) > 0 {
		b.WriteByte('\n')
		for _, rel := range s.Relationships {
			fromID := sanitizeIdentifier(rel.FromTable)
			toID := sanitizeIdentifier(rel.ToTable)
			connector := mermaidConnector(rel)
			label := relationshipLabel(rel)
			fmt.Fprintf(&b, "    %s %s %s : %q\n", fromID, connector, toID, label)
		}
	}

	return b.String(), nil
}

func mermaidConnector(rel *schema.Relationship) string {
	switch rel.Cardinality {
	case schema.CardinalityOneToOne:
		if rel.Optional {
			return "||--o|"
		}
		return "||--||"
	case schema.CardinalityManyToMany:
		return "}o--o{"
	default: // one-to-many
		if rel.Optional {
			return "|o--o{"
		}
		return "||--o{"
	}
}

func relationshipLabel(rel *schema.Relationship) string {
	if rel.Cardinality == schema.CardinalityManyToMany && rel.ThroughTable != "" {
		return "through " + rel.ThroughTable
	}
	if rel.Label != "" {
		return rel.Label
	}
	if rel.ToColumn != "" {
		return rel.ToColumn
	}
	return "relates"
}

func columnKeys(col *schema.Column) string {
	var keys []string
	if col.PrimaryKey {
		keys = append(keys, "PK")
	}
	if col.References != nil {
		keys = append(keys, "FK")
	}
	if col.Unique && !col.PrimaryKey {
		keys = append(keys, "UK")
	}
	return strings.Join(keys, ",")
}

func columnComment(col *schema.Column) string {
	var parts []string
	if col.Nullable {
		parts = append(parts, "nullable")
	} else if !col.PrimaryKey {
		parts = append(parts, "NOT NULL")
	}
	if col.AutoIncrement {
		parts = append(parts, "auto_increment")
	}
	if col.DefaultValue != "" {
		parts = append(parts, "default: "+strings.ReplaceAll(col.DefaultValue, `"`, `'`))
	}
	if col.Comment != "" {
		parts = append(parts, strings.ReplaceAll(col.Comment, `"`, `'`))
	}
	return strings.Join(parts, ", ")
}

func sanitizeMermaidType(t string) string {
	if t == "" {
		return "unknown"
	}
	// Mermaid erDiagram attribute types cannot contain spaces or commas.
	s := strings.ReplaceAll(t, ",", "_")
	s = strings.ReplaceAll(s, " ", "_")
	return s
}

func sanitizeIdentifier(name string) string {
	if name == "" {
		return "unknown"
	}
	var out strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			out.WriteRune(r)
		} else {
			out.WriteByte('_')
		}
	}
	return out.String()
}
