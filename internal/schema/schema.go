package schema

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Cardinality describes the multiplicity of a relationship between two tables.
type Cardinality string

const (
	CardinalityOneToOne   Cardinality = "one-to-one"
	CardinalityOneToMany  Cardinality = "one-to-many"
	CardinalityManyToMany Cardinality = "many-to-many"
)

// WarningSeverity classifies the urgency of an analysis or reconciliation warning.
type WarningSeverity string

const (
	SeverityInfo  WarningSeverity = "info"
	SeverityWarn  WarningSeverity = "warn"
	SeverityError WarningSeverity = "error"
)

// Schema is the ORM-agnostic intermediate representation (IR) of a database schema.
type Schema struct {
	Name          string          `json:"name"`
	Source        string          `json:"source"`
	Dialect       string          `json:"dialect,omitempty"`
	Tables        []*Table        `json:"tables"`
	Relationships []*Relationship `json:"relationships"`
	Warnings      []Warning       `json:"warnings,omitempty"`
}

// Table represents a relational table or Sequelize model.
type Table struct {
	Name        string        `json:"name"`
	ModelName   string        `json:"modelName,omitempty"`
	SourceFile  string        `json:"sourceFile,omitempty"`
	Columns     []*Column     `json:"columns"`
	Indexes     []*Index      `json:"indexes,omitempty"`
	Constraints []*Constraint `json:"constraints,omitempty"`
	IsThrough   bool          `json:"isThrough,omitempty"`
	Timestamps  *bool         `json:"timestamps,omitempty"`
	Underscored bool          `json:"underscored,omitempty"`
	Paranoid    bool          `json:"paranoid,omitempty"`
	Comment     string        `json:"comment,omitempty"`
}

// Column represents a column within a Table.
type Column struct {
	Name          string         `json:"name"`
	PropertyName  string         `json:"propertyName,omitempty"`
	Type          string         `json:"type"`
	RawType       string         `json:"rawType,omitempty"`
	PrimaryKey    bool           `json:"primaryKey,omitempty"`
	AutoIncrement bool           `json:"autoIncrement,omitempty"`
	Nullable      bool           `json:"nullable"`
	Unique        bool           `json:"unique,omitempty"`
	UniqueGroup   string         `json:"uniqueGroup,omitempty"`
	DefaultValue  string         `json:"defaultValue,omitempty"`
	References    *ForeignKeyRef `json:"references,omitempty"`
	Comment       string         `json:"comment,omitempty"`
}

// ForeignKeyRef captures an inline or constraint-based foreign key reference.
type ForeignKeyRef struct {
	Table    string `json:"table"`
	Column   string `json:"column"`
	OnDelete string `json:"onDelete,omitempty"`
	OnUpdate string `json:"onUpdate,omitempty"`
}

// Index represents a database index on one or more columns.
type Index struct {
	Name    string   `json:"name,omitempty"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique,omitempty"`
	Type    string   `json:"type,omitempty"`
}

// Constraint represents a table-level constraint (PRIMARY KEY, FOREIGN KEY, UNIQUE, CHECK).
type Constraint struct {
	Name       string   `json:"name,omitempty"`
	Type       string   `json:"type"`
	Columns    []string `json:"columns"`
	RefTable   string   `json:"refTable,omitempty"`
	RefColumns []string `json:"refColumns,omitempty"`
	OnDelete   string   `json:"onDelete,omitempty"`
	OnUpdate   string   `json:"onUpdate,omitempty"`
}

// Relationship represents a normalized, deduplicated association between two tables.
// FromTable is the "parent" / "one" side (or left side for many-to-many).
// ToTable is the "child" / "many" side (or right side for many-to-many).
type Relationship struct {
	ID           string      `json:"id"`
	FromTable    string      `json:"fromTable"`
	FromColumn   string      `json:"fromColumn"`
	ToTable      string      `json:"toTable"`
	ToColumn     string      `json:"toColumn"`
	Cardinality  Cardinality `json:"cardinality"`
	Label        string      `json:"label,omitempty"`
	ThroughTable string      `json:"throughTable,omitempty"`
	OnDelete     string      `json:"onDelete,omitempty"`
	OnUpdate     string      `json:"onUpdate,omitempty"`
	Optional     bool        `json:"optional,omitempty"`
	Source       string      `json:"source,omitempty"`
}

// Warning captures non-fatal parsing limitations, unresolved references, or dynamic migration patterns.
type Warning struct {
	Code     string          `json:"code"`
	Severity WarningSeverity `json:"severity"`
	File     string          `json:"file,omitempty"`
	Line     int             `json:"line,omitempty"`
	Message  string          `json:"message"`
	Hint     string          `json:"hint,omitempty"`
}

// NewSchema creates an initialized Schema value.
func NewSchema(name, source string) *Schema {
	return &Schema{
		Name:          name,
		Source:        source,
		Tables:        make([]*Table, 0),
		Relationships: make([]*Relationship, 0),
		Warnings:      make([]Warning, 0),
	}
}

// FindTable returns a table by exact or case-insensitive name.
func (s *Schema) FindTable(name string) *Table {
	for _, t := range s.Tables {
		if t.Name == name {
			return t
		}
	}
	lower := strings.ToLower(name)
	for _, t := range s.Tables {
		if strings.ToLower(t.Name) == lower || strings.ToLower(t.ModelName) == lower {
			return t
		}
	}
	return nil
}

// UpsertTable adds a table if not already present, or returns the existing one.
func (s *Schema) UpsertTable(t *Table) *Table {
	if existing := s.FindTable(t.Name); existing != nil {
		return existing
	}
	s.Tables = append(s.Tables, t)
	return t
}

// RemoveTable removes a table by name if present.
func (s *Schema) RemoveTable(name string) bool {
	for i, t := range s.Tables {
		if strings.EqualFold(t.Name, name) {
			s.Tables = append(s.Tables[:i], s.Tables[i+1:]...)
			return true
		}
	}
	return false
}

// FindColumn returns a column on a table by exact or case-insensitive name.
func (t *Table) FindColumn(name string) *Column {
	for _, c := range t.Columns {
		if c.Name == name {
			return c
		}
	}
	lower := strings.ToLower(name)
	for _, c := range t.Columns {
		if strings.ToLower(c.Name) == lower || strings.ToLower(c.PropertyName) == lower {
			return c
		}
	}
	return nil
}

// UpsertColumn adds or updates a column on a table.
func (t *Table) UpsertColumn(col *Column) {
	for i, existing := range t.Columns {
		if strings.EqualFold(existing.Name, col.Name) {
			t.Columns[i] = col
			return
		}
	}
	t.Columns = append(t.Columns, col)
}

// PrimaryKeyColumns returns all primary key column names in order.
func (t *Table) PrimaryKeyColumns() []string {
	var pks []string
	for _, c := range t.Columns {
		if c.PrimaryKey {
			pks = append(pks, c.Name)
		}
	}
	return pks
}

// Normalize sorts tables, indexes, constraints, relationships, and warnings deterministically.
func (s *Schema) Normalize() {
	sort.SliceStable(s.Tables, func(i, j int) bool {
		return s.Tables[i].Name < s.Tables[j].Name
	})

	for _, t := range s.Tables {
		sort.SliceStable(t.Indexes, func(i, j int) bool {
			if t.Indexes[i].Name != t.Indexes[j].Name {
				return t.Indexes[i].Name < t.Indexes[j].Name
			}
			return strings.Join(t.Indexes[i].Columns, ",") < strings.Join(t.Indexes[j].Columns, ",")
		})
		sort.SliceStable(t.Constraints, func(i, j int) bool {
			if t.Constraints[i].Type != t.Constraints[j].Type {
				return t.Constraints[i].Type < t.Constraints[j].Type
			}
			return t.Constraints[i].Name < t.Constraints[j].Name
		})
	}

	sort.SliceStable(s.Relationships, func(i, j int) bool {
		a, b := s.Relationships[i], s.Relationships[j]
		if a.FromTable != b.FromTable {
			return a.FromTable < b.FromTable
		}
		if a.ToTable != b.ToTable {
			return a.ToTable < b.ToTable
		}
		if a.ToColumn != b.ToColumn {
			return a.ToColumn < b.ToColumn
		}
		return a.FromColumn < b.FromColumn
	})

	// Deduplicate identical warnings and sort deterministically.
	seenWarn := make(map[string]struct{}, len(s.Warnings))
	deduped := make([]Warning, 0, len(s.Warnings))
	for _, w := range s.Warnings {
		key := fmt.Sprintf("%s|%s|%d|%s", w.Code, w.File, w.Line, w.Message)
		if _, ok := seenWarn[key]; ok {
			continue
		}
		seenWarn[key] = struct{}{}
		deduped = append(deduped, w)
	}
	sort.SliceStable(deduped, func(i, j int) bool {
		if deduped[i].File != deduped[j].File {
			return deduped[i].File < deduped[j].File
		}
		if deduped[i].Line != deduped[j].Line {
			return deduped[i].Line < deduped[j].Line
		}
		return deduped[i].Code < deduped[j].Code
	})
	s.Warnings = deduped
}

var typeArgsRegex = regexp.MustCompile(`(?i)^(?:datatypes|sequelize)\.(?:([a-z0-9_]+))(?:\(([^)]*)\))?$`)
var sqlArgsRegex = regexp.MustCompile(`(?i)^([a-z0-9_ ]+?)(?:\(([^)]*)\))?$`)

// NormalizeType converts Sequelize DataType expressions, SQL types, or TS types into a canonical SQL type string.
func NormalizeType(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "unknown"
	}

	// Handle chained modifiers like DataTypes.STRING(100).BINARY or Sequelize.INTEGER.UNSIGNED
	cleaned = strings.ReplaceAll(cleaned, "\n", " ")
	cleaned = strings.TrimSpace(cleaned)

	// Extract DataTypes.X(...) or Sequelize.X(...)
	if m := typeArgsRegex.FindStringSubmatch(cleaned); m != nil {
		base := strings.ToUpper(m[1])
		args := cleanTypeArgs(m[2])
		return mapCanonicalType(base, args)
	}

	// Handle DataType.ARRAY(DataType.STRING)
	upper := strings.ToUpper(cleaned)
	if strings.Contains(upper, "ARRAY(") {
		return "array"
	}
	if strings.Contains(upper, "ENUM(") {
		return "enum"
	}

	// Strip trailing .UNSIGNED / .ZEROFILL / .BINARY if present
	if idx := strings.Index(cleaned, ")."); idx != -1 {
		prefix := cleaned[:idx+1]
		if m := typeArgsRegex.FindStringSubmatch(prefix); m != nil {
			return mapCanonicalType(strings.ToUpper(m[1]), cleanTypeArgs(m[2]))
		}
	}
	if strings.HasPrefix(upper, "DATATYPE.") || strings.HasPrefix(upper, "DATATYPES.") || strings.HasPrefix(upper, "SEQUELIZE.") {
		parts := strings.Split(cleaned, ".")
		if len(parts) >= 2 {
			basePart := parts[1]
			if parenIdx := strings.Index(basePart, "("); parenIdx != -1 {
				base := strings.ToUpper(basePart[:parenIdx])
				args := cleanTypeArgs(strings.TrimSuffix(basePart[parenIdx+1:], ")"))
				return mapCanonicalType(base, args)
			}
			return mapCanonicalType(strings.ToUpper(basePart), "")
		}
	}

	// TypeScript primitive fallback
	switch strings.ToLower(cleaned) {
	case "string":
		return "varchar(255)"
	case "number":
		return "integer"
	case "boolean":
		return "boolean"
	case "date":
		return "timestamp"
	case "object", "record<string, any>", "record<string, unknown>", "any":
		return "jsonb"
	}

	// Raw SQL type parsing
	if m := sqlArgsRegex.FindStringSubmatch(cleaned); m != nil {
		base := strings.ToUpper(strings.TrimSpace(m[1]))
		args := cleanTypeArgs(m[2])
		return mapCanonicalType(base, args)
	}

	return strings.ToLower(cleaned)
}

func cleanTypeArgs(args string) string {
	args = strings.TrimSpace(args)
	if args == "" {
		return ""
	}
	parts := strings.Split(args, ",")
	for i := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(parts[i]), `"'`)
	}
	return strings.Join(parts, ",")
}

func mapCanonicalType(base, args string) string {
	switch base {
	case "STRING", "VARCHAR", "CHARACTER VARYING":
		if args != "" {
			return fmt.Sprintf("varchar(%s)", args)
		}
		return "varchar(255)"
	case "CHAR", "CHARACTER":
		if args != "" {
			return fmt.Sprintf("char(%s)", args)
		}
		return "char(1)"
	case "TEXT", "TINYTEXT", "MEDIUMTEXT", "LONGTEXT", "CITEXT":
		return "text"
	case "INTEGER", "INT", "INT4", "MEDIUMINT":
		return "integer"
	case "BIGINT", "INT8":
		return "bigint"
	case "SMALLINT", "INT2", "TINYINT":
		if base == "TINYINT" && args == "1" {
			return "boolean"
		}
		return "smallint"
	case "FLOAT", "REAL", "FLOAT4":
		return "float"
	case "DOUBLE", "DOUBLE PRECISION", "FLOAT8":
		return "double"
	case "DECIMAL", "NUMERIC":
		if args != "" {
			return fmt.Sprintf("decimal(%s)", args)
		}
		return "decimal"
	case "BOOLEAN", "BOOL":
		return "boolean"
	case "DATE", "TIMESTAMP", "TIMESTAMPTZ", "TIMESTAMP WITH TIME ZONE", "TIMESTAMP WITHOUT TIME ZONE", "DATETIME":
		return "timestamp"
	case "DATEONLY":
		return "date"
	case "TIME", "TIME WITHOUT TIME ZONE":
		return "time"
	case "UUID", "UUIDV4", "UUIDV1":
		return "uuid"
	case "JSON":
		return "json"
	case "JSONB":
		return "jsonb"
	case "BLOB", "BYTEA", "BINARY", "VARBINARY":
		return "bytea"
	case "ENUM":
		return "enum"
	case "ARRAY":
		return "array"
	case "INET":
		return "inet"
	case "GEOMETRY", "GEOGRAPHY":
		return strings.ToLower(base)
	default:
		if args != "" {
			return fmt.Sprintf("%s(%s)", strings.ToLower(base), args)
		}
		return strings.ToLower(base)
	}
}

// AreTypesCompatible compares two canonical types with practical SQL equivalence rules.
func AreTypesCompatible(a, b string) bool {
	na := NormalizeType(a)
	nb := NormalizeType(b)
	if na == nb {
		return true
	}
	// Strip length parameters for broad compatibility check when one side uses default length
	baseA := strings.Split(na, "(")[0]
	baseB := strings.Split(nb, "(")[0]
	if baseA == baseB {
		// e.g. varchar(255) vs varchar(120) should still flag if explicit different lengths,
		// unless one has no length specified.
		if !strings.Contains(na, "(") || !strings.Contains(nb, "(") {
			return true
		}
	}
	if (baseA == "json" && baseB == "jsonb") || (baseA == "jsonb" && baseB == "json") {
		return true
	}
	return false
}

// ToSnakeCase converts CamelCase or PascalCase identifiers into snake_case.
func ToSnakeCase(s string) string {
	if s == "" {
		return ""
	}
	var out strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := runes[i-1]
				nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if prev != '_' && (unicode.IsLower(prev) || unicode.IsDigit(prev) || nextLower) {
					out.WriteRune('_')
				}
			}
			out.WriteRune(unicode.ToLower(r))
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// DefaultTableName derives a Sequelize-style table name from a model class name.
func DefaultTableName(modelName string, underscored bool) string {
	name := ToSnakeCase(modelName)
	return Pluralize(name)
}

// Pluralize applies pragmatic English pluralization rules matching Sequelize's inflection defaults.
func Pluralize(word string) string {
	if word == "" {
		return ""
	}
	lower := strings.ToLower(word)
	irregular := map[string]string{
		"person":   "people",
		"child":    "children",
		"man":      "men",
		"woman":    "women",
		"status":   "statuses",
		"category": "categories",
	}
	if p, ok := irregular[lower]; ok {
		return p
	}
	if strings.HasSuffix(lower, "s") || strings.HasSuffix(lower, "x") ||
		strings.HasSuffix(lower, "z") || strings.HasSuffix(lower, "ch") || strings.HasSuffix(lower, "sh") {
		if strings.HasSuffix(lower, "ies") || strings.HasSuffix(lower, "ses") {
			return lower
		}
		// Keep already-plural snake_case endings simple unless clearly singular like "status" or "address"
		if strings.HasSuffix(lower, "ss") {
			return lower + "es"
		}
		if strings.HasSuffix(lower, "s") {
			return lower
		}
		return lower + "es"
	}
	if strings.HasSuffix(lower, "y") && len(lower) > 1 {
		prev := lower[len(lower)-2]
		if !strings.ContainsRune("aeiou", rune(prev)) {
			return lower[:len(lower)-1] + "ies"
		}
	}
	return lower + "s"
}
