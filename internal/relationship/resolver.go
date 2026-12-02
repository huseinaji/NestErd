package relationship

import (
	"fmt"
	"strings"

	"github.com/nesterd/nester/internal/schema"
)

// RawAssociation represents a raw Sequelize decorator association before normalization and deduplication.
type RawAssociation struct {
	Kind         string // BelongsTo, HasMany, HasOne, BelongsToMany
	SourceTable  string
	SourceModel  string
	TargetTable  string
	TargetModel  string
	ThroughTable string
	ThroughModel string
	ForeignKey   string
	OtherKey     string
	SourceKey    string
	TargetKey    string
	PropertyName string
	SourceFile   string
	Line         int
}

// Resolve normalizes raw associations and column foreign keys into deduplicated schema.Relationships.
func Resolve(s *schema.Schema, rawAssocs []RawAssociation) {
	// Track canonical relationship pairs to prevent duplicates from inverse associations
	// (e.g., User @HasMany Post + Post @BelongsTo User).
	seen := make(map[string]*schema.Relationship)

	// 1. Process explicit associations from entities.
	// Process BelongsTo first so FK column & optionality take precedence over HasMany/HasOne.
	ordered := make([]RawAssociation, 0, len(rawAssocs))
	for _, r := range rawAssocs {
		if r.Kind == "BelongsTo" {
			ordered = append(ordered, r)
		}
	}
	for _, r := range rawAssocs {
		if r.Kind != "BelongsTo" {
			ordered = append(ordered, r)
		}
	}

	for _, r := range ordered {
		switch r.Kind {
		case "BelongsTo":
			resolveBelongsTo(s, r, seen)
		case "HasMany":
			resolveHasMany(s, r, seen)
		case "HasOne":
			resolveHasOne(s, r, seen)
		case "BelongsToMany":
			resolveBelongsToMany(s, r, seen)
		}
	}

	// 2. Process column-level foreign keys (from @ForeignKey or migrations) that were not already
	// covered by an association.
	for _, tbl := range s.Tables {
		for _, col := range tbl.Columns {
			if col.References == nil {
				continue
			}
			refTable := resolveTableName(s, col.References.Table)
			if refTable == "" {
				s.Warnings = append(s.Warnings, schema.Warning{
					Code:     "UNRESOLVED_FOREIGN_KEY",
					Severity: schema.SeverityWarn,
					File:     tbl.SourceFile,
					Message:  fmt.Sprintf("Foreign key %s.%s references unknown table %q", tbl.Name, col.Name, col.References.Table),
					Hint:     "Ensure the referenced model/table is included in the scan paths.",
				})
				refTable = col.References.Table
			}
			refCol := col.References.Column
			if refCol == "" {
				refCol = primaryKeyOrID(s, refTable)
			}

			card := schema.CardinalityOneToMany
			if col.Unique || (col.PrimaryKey && len(tbl.PrimaryKeyColumns()) == 1) {
				card = schema.CardinalityOneToOne
			}

			rel := &schema.Relationship{
				FromTable:  refTable,
				FromColumn: refCol,
				ToTable:    tbl.Name,
				ToColumn:   col.Name,
				Cardinality: card,
				OnDelete:   col.References.OnDelete,
				OnUpdate:   col.References.OnUpdate,
				Optional:   col.Nullable,
				Source:     "foreign-key",
			}
			upsertRelationship(s, seen, rel)
		}

		// Also process table-level FOREIGN KEY constraints.
		for _, c := range tbl.Constraints {
			if !strings.EqualFold(c.Type, "FOREIGN KEY") || len(c.Columns) == 0 || c.RefTable == "" {
				continue
			}
			refTable := resolveTableName(s, c.RefTable)
			if refTable == "" {
				s.Warnings = append(s.Warnings, schema.Warning{
					Code:     "UNRESOLVED_FOREIGN_KEY",
					Severity: schema.SeverityWarn,
					File:     tbl.SourceFile,
					Message:  fmt.Sprintf("Constraint %q on %s(%s) references unknown table %q", c.Name, tbl.Name, strings.Join(c.Columns, ","), c.RefTable),
				})
				refTable = c.RefTable
			}
			refCol := "id"
			if len(c.RefColumns) > 0 && c.RefColumns[0] != "" {
				refCol = c.RefColumns[0]
			}
			colName := c.Columns[0]
			optional := true
			if col := tbl.FindColumn(colName); col != nil {
				optional = col.Nullable
			}
			rel := &schema.Relationship{
				FromTable:   refTable,
				FromColumn:  refCol,
				ToTable:     tbl.Name,
				ToColumn:    colName,
				Cardinality: schema.CardinalityOneToMany,
				OnDelete:    c.OnDelete,
				OnUpdate:    c.OnUpdate,
				Optional:    optional,
				Source:      "constraint",
			}
			upsertRelationship(s, seen, rel)
		}
	}
}

func resolveBelongsTo(s *schema.Schema, r RawAssociation, seen map[string]*schema.Relationship) {
	parentTable := resolveTableName(s, r.TargetTable)
	if parentTable == "" {
		parentTable = r.TargetTable
	}
	if parentTable == "" {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "UNRESOLVED_ASSOCIATION",
			Severity: schema.SeverityWarn,
			File:     r.SourceFile,
			Line:     r.Line,
			Message:  fmt.Sprintf("Could not resolve @BelongsTo target model %q on %s.%s", r.TargetModel, r.SourceTable, r.PropertyName),
		})
		return
	}

	fkCol := r.ForeignKey
	if fkCol == "" {
		fkCol = inferFKColumn(s, r.SourceTable, parentTable, r.TargetModel)
	}
	targetKey := r.TargetKey
	if targetKey == "" {
		targetKey = primaryKeyOrID(s, parentTable)
	}

	optional := true
	if childTbl := s.FindTable(r.SourceTable); childTbl != nil {
		if col := childTbl.FindColumn(fkCol); col != nil {
			fkCol = col.Name
			optional = col.Nullable
			if col.References == nil {
				col.References = &schema.ForeignKeyRef{
					Table:  parentTable,
					Column: targetKey,
				}
			}
		}
	}

	rel := &schema.Relationship{
		FromTable:   parentTable,
		FromColumn:  targetKey,
		ToTable:     r.SourceTable,
		ToColumn:    fkCol,
		Cardinality: schema.CardinalityOneToMany,
		Label:       r.PropertyName,
		Optional:    optional,
		Source:      "entity-association",
	}
	upsertRelationship(s, seen, rel)
}

func resolveHasMany(s *schema.Schema, r RawAssociation, seen map[string]*schema.Relationship) {
	childTable := resolveTableName(s, r.TargetTable)
	if childTable == "" {
		childTable = r.TargetTable
	}
	if childTable == "" {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "UNRESOLVED_ASSOCIATION",
			Severity: schema.SeverityWarn,
			File:     r.SourceFile,
			Line:     r.Line,
			Message:  fmt.Sprintf("Could not resolve @HasMany target model %q on %s.%s", r.TargetModel, r.SourceTable, r.PropertyName),
		})
		return
	}

	fkCol := r.ForeignKey
	if fkCol == "" {
		fkCol = inferFKColumn(s, childTable, r.SourceTable, r.SourceModel)
	}
	sourceKey := r.SourceKey
	if sourceKey == "" {
		sourceKey = primaryKeyOrID(s, r.SourceTable)
	}

	optional := true
	if childTbl := s.FindTable(childTable); childTbl != nil {
		if col := childTbl.FindColumn(fkCol); col != nil {
			fkCol = col.Name
			optional = col.Nullable
		}
	}

	rel := &schema.Relationship{
		FromTable:   r.SourceTable,
		FromColumn:  sourceKey,
		ToTable:     childTable,
		ToColumn:    fkCol,
		Cardinality: schema.CardinalityOneToMany,
		Label:       r.PropertyName,
		Optional:    optional,
		Source:      "entity-association",
	}
	upsertRelationship(s, seen, rel)
}

func resolveHasOne(s *schema.Schema, r RawAssociation, seen map[string]*schema.Relationship) {
	childTable := resolveTableName(s, r.TargetTable)
	if childTable == "" {
		childTable = r.TargetTable
	}
	if childTable == "" {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "UNRESOLVED_ASSOCIATION",
			Severity: schema.SeverityWarn,
			File:     r.SourceFile,
			Line:     r.Line,
			Message:  fmt.Sprintf("Could not resolve @HasOne target model %q on %s.%s", r.TargetModel, r.SourceTable, r.PropertyName),
		})
		return
	}

	fkCol := r.ForeignKey
	if fkCol == "" {
		fkCol = inferFKColumn(s, childTable, r.SourceTable, r.SourceModel)
	}
	sourceKey := r.SourceKey
	if sourceKey == "" {
		sourceKey = primaryKeyOrID(s, r.SourceTable)
	}

	optional := true
	if childTbl := s.FindTable(childTable); childTbl != nil {
		if col := childTbl.FindColumn(fkCol); col != nil {
			fkCol = col.Name
			optional = col.Nullable
		}
	}

	// If an inverse BelongsTo already registered this pair as 1:N, upgrade it to 1:1.
	key := canonicalEdgeKey(r.SourceTable, sourceKey, childTable, fkCol)
	if existing, ok := seen[key]; ok {
		existing.Cardinality = schema.CardinalityOneToOne
		if existing.Label == "" {
			existing.Label = r.PropertyName
		}
		return
	}

	rel := &schema.Relationship{
		FromTable:   r.SourceTable,
		FromColumn:  sourceKey,
		ToTable:     childTable,
		ToColumn:    fkCol,
		Cardinality: schema.CardinalityOneToOne,
		Label:       r.PropertyName,
		Optional:    optional,
		Source:      "entity-association",
	}
	upsertRelationship(s, seen, rel)
}

func resolveBelongsToMany(s *schema.Schema, r RawAssociation, seen map[string]*schema.Relationship) {
	targetTable := resolveTableName(s, r.TargetTable)
	if targetTable == "" {
		targetTable = r.TargetTable
	}
	if targetTable == "" {
		return
	}

	throughTable := resolveTableName(s, r.ThroughTable)
	if throughTable == "" {
		throughTable = r.ThroughTable
	}

	// If the through table exists as a concrete table in the schema (e.g., user_roles),
	// link both sides to the through table (A ||--o{ Through }o--|| B) and avoid adding
	// a redundant direct M:N edge.
	if throughTable != "" {
		if throughTbl := s.FindTable(throughTable); throughTbl != nil {
			throughTbl.IsThrough = true
			srcKey := r.SourceKey
			if srcKey == "" {
				srcKey = primaryKeyOrID(s, r.SourceTable)
			}
			fk := r.ForeignKey
			if fk == "" {
				fk = inferFKColumn(s, throughTbl.Name, r.SourceTable, r.SourceModel)
			}
			upsertRelationship(s, seen, &schema.Relationship{
				FromTable:   r.SourceTable,
				FromColumn:  srcKey,
				ToTable:     throughTbl.Name,
				ToColumn:    fk,
				Cardinality: schema.CardinalityOneToMany,
				Label:       r.PropertyName,
				ThroughTable: throughTbl.Name,
				Source:      "entity-association",
			})

			tgtKey := r.TargetKey
			if tgtKey == "" {
				tgtKey = primaryKeyOrID(s, targetTable)
			}
			otherKey := r.OtherKey
			if otherKey == "" {
				otherKey = inferFKColumn(s, throughTbl.Name, targetTable, r.TargetModel)
			}
			upsertRelationship(s, seen, &schema.Relationship{
				FromTable:   targetTable,
				FromColumn:  tgtKey,
				ToTable:     throughTbl.Name,
				ToColumn:    otherKey,
				Cardinality: schema.CardinalityOneToMany,
				ThroughTable: throughTbl.Name,
				Source:      "entity-association",
			})
			return
		}
	}

	// Implicit string-based through table without a dedicated model file:
	// represent as a canonical deduplicated many-to-many edge (alphabetically ordered pair).
	leftTable, rightTable := r.SourceTable, targetTable
	leftCol, rightCol := primaryKeyOrID(s, leftTable), primaryKeyOrID(s, rightTable)
	if leftTable > rightTable {
		leftTable, rightTable = rightTable, leftTable
		leftCol, rightCol = rightCol, leftCol
	}

	rel := &schema.Relationship{
		FromTable:    leftTable,
		FromColumn:   leftCol,
		ToTable:      rightTable,
		ToColumn:     rightCol,
		Cardinality:  schema.CardinalityManyToMany,
		ThroughTable: throughTable,
		Label:        r.PropertyName,
		Source:       "entity-association",
	}
	upsertRelationship(s, seen, rel)
}

func upsertRelationship(s *schema.Schema, seen map[string]*schema.Relationship, rel *schema.Relationship) {
	key := canonicalEdgeKey(rel.FromTable, rel.FromColumn, rel.ToTable, rel.ToColumn)
	if rel.Cardinality == schema.CardinalityManyToMany {
		key = fmt.Sprintf("m2m:%s:%s:%s", rel.FromTable, rel.ToTable, rel.ThroughTable)
	}
	rel.ID = key
	if existing, ok := seen[key]; ok {
		// Merge metadata without duplicating the edge.
		if existing.Label == "" && rel.Label != "" {
			existing.Label = rel.Label
		}
		if existing.OnDelete == "" && rel.OnDelete != "" {
			existing.OnDelete = rel.OnDelete
		}
		if existing.OnUpdate == "" && rel.OnUpdate != "" {
			existing.OnUpdate = rel.OnUpdate
		}
		if existing.Cardinality == schema.CardinalityOneToMany && rel.Cardinality == schema.CardinalityOneToOne {
			existing.Cardinality = schema.CardinalityOneToOne
		}
		return
	}
	seen[key] = rel
	s.Relationships = append(s.Relationships, rel)
}

func canonicalEdgeKey(fromTable, fromCol, toTable, toCol string) string {
	return strings.ToLower(fmt.Sprintf("%s.%s->%s.%s", fromTable, fromCol, toTable, toCol))
}

func resolveTableName(s *schema.Schema, candidate string) string {
	if candidate == "" {
		return ""
	}
	if t := s.FindTable(candidate); t != nil {
		return t.Name
	}
	return ""
}

func primaryKeyOrID(s *schema.Schema, tableName string) string {
	if t := s.FindTable(tableName); t != nil {
		if pks := t.PrimaryKeyColumns(); len(pks) > 0 {
			return pks[0]
		}
	}
	return "id"
}

func inferFKColumn(s *schema.Schema, childTableName, parentTableName, parentModelName string) string {
	childTbl := s.FindTable(childTableName)
	candidates := []string{}
	if parentModelName != "" {
		snake := schema.ToSnakeCase(parentModelName)
		candidates = append(candidates,
			snake+"_id",
			strings.ToLower(parentModelName[:1])+parentModelName[1:]+"Id",
			snake+"Id",
		)
	}
	if parentTableName != "" {
		singular := strings.TrimSuffix(parentTableName, "s")
		candidates = append(candidates, singular+"_id", singular+"Id")
	}

	if childTbl != nil {
		for _, cand := range candidates {
			if col := childTbl.FindColumn(cand); col != nil {
				return col.Name
			}
		}
		// Check if any column has References pointing to parentTableName.
		for _, col := range childTbl.Columns {
			if col.References != nil && strings.EqualFold(col.References.Table, parentTableName) {
				return col.Name
			}
		}
		if childTbl.Underscored && len(candidates) > 0 {
			return candidates[0]
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "id"
}
