package reconciler

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nesterd/nester/internal/schema"
)

// IssueType categorizes a schema drift finding between two sources.
type IssueType string

const (
	IssueMissingTableInSource  IssueType = "missing_table_in_source"
	IssueMissingTableInTarget  IssueType = "missing_table_in_target"
	IssueMissingColumnInSource IssueType = "missing_column_in_source"
	IssueMissingColumnInTarget IssueType = "missing_column_in_target"
	IssueTypeMismatch          IssueType = "type_mismatch"
	IssueNullabilityMismatch   IssueType = "nullability_mismatch"
	IssuePrimaryKeyMismatch    IssueType = "primary_key_mismatch"
	IssueForeignKeyMismatch    IssueType = "foreign_key_mismatch"
)

// Issue represents a single reconciliation difference.
type Issue struct {
	Type    IssueType `json:"type"`
	Table   string    `json:"table"`
	Column  string    `json:"column,omitempty"`
	Message string    `json:"message"`
}

// Report summarizes reconciliation between a source schema (e.g. entities) and a target schema (e.g. migrations).
type Report struct {
	SourceName string  `json:"sourceName"`
	TargetName string  `json:"targetName"`
	Issues     []Issue `json:"issues"`
}

// HasDrift reports whether any differences were detected.
func (r *Report) HasDrift() bool {
	return len(r.Issues) > 0
}

// Reconcile compares sourceSchema against targetSchema without mutating either input.
func Reconcile(sourceSchema, targetSchema *schema.Schema) *Report {
	report := &Report{
		SourceName: sourceSchema.Source,
		TargetName: targetSchema.Source,
		Issues:     make([]Issue, 0),
	}

	srcTables := make(map[string]*schema.Table, len(sourceSchema.Tables))
	for _, t := range sourceSchema.Tables {
		srcTables[strings.ToLower(t.Name)] = t
	}
	tgtTables := make(map[string]*schema.Table, len(targetSchema.Tables))
	for _, t := range targetSchema.Tables {
		tgtTables[strings.ToLower(t.Name)] = t
	}

	// Check tables present in source missing from target.
	for key, srcTbl := range srcTables {
		tgtTbl, ok := tgtTables[key]
		if !ok {
			report.Issues = append(report.Issues, Issue{
				Type:    IssueMissingTableInTarget,
				Table:   srcTbl.Name,
				Message: fmt.Sprintf("Table %q exists in %s but is missing from %s", srcTbl.Name, sourceSchema.Source, targetSchema.Source),
			})
			continue
		}
		compareTables(srcTbl, tgtTbl, sourceSchema.Source, targetSchema.Source, report)
	}

	// Check tables present in target missing from source.
	for key, tgtTbl := range tgtTables {
		if _, ok := srcTables[key]; !ok {
			report.Issues = append(report.Issues, Issue{
				Type:    IssueMissingTableInSource,
				Table:   tgtTbl.Name,
				Message: fmt.Sprintf("Table %q exists in %s but is missing from %s", tgtTbl.Name, targetSchema.Source, sourceSchema.Source),
			})
		}
	}

	// Compare relationships (foreign key level).
	compareRelationships(sourceSchema, targetSchema, report)

	sort.SliceStable(report.Issues, func(i, j int) bool {
		if report.Issues[i].Table != report.Issues[j].Table {
			return report.Issues[i].Table < report.Issues[j].Table
		}
		if report.Issues[i].Column != report.Issues[j].Column {
			return report.Issues[i].Column < report.Issues[j].Column
		}
		return report.Issues[i].Type < report.Issues[j].Type
	})

	return report
}

func compareTables(src, tgt *schema.Table, srcLabel, tgtLabel string, report *Report) {
	srcCols := make(map[string]*schema.Column, len(src.Columns))
	for _, c := range src.Columns {
		srcCols[strings.ToLower(c.Name)] = c
	}
	tgtCols := make(map[string]*schema.Column, len(tgt.Columns))
	for _, c := range tgt.Columns {
		tgtCols[strings.ToLower(c.Name)] = c
	}

	for key, sc := range srcCols {
		tc, ok := tgtCols[key]
		if !ok {
			report.Issues = append(report.Issues, Issue{
				Type:    IssueMissingColumnInTarget,
				Table:   src.Name,
				Column:  sc.Name,
				Message: fmt.Sprintf("Column %s.%s exists in %s but is missing from %s", src.Name, sc.Name, srcLabel, tgtLabel),
			})
			continue
		}

		if !schema.AreTypesCompatible(sc.Type, tc.Type) {
			report.Issues = append(report.Issues, Issue{
				Type:    IssueTypeMismatch,
				Table:   src.Name,
				Column:  sc.Name,
				Message: fmt.Sprintf("Type mismatch on %s.%s: %s has %s, %s has %s", src.Name, sc.Name, srcLabel, sc.Type, tgtLabel, tc.Type),
			})
		}

		if sc.PrimaryKey != tc.PrimaryKey {
			report.Issues = append(report.Issues, Issue{
				Type:    IssuePrimaryKeyMismatch,
				Table:   src.Name,
				Column:  sc.Name,
				Message: fmt.Sprintf("Primary key mismatch on %s.%s: %s=%v, %s=%v", src.Name, sc.Name, srcLabel, sc.PrimaryKey, tgtLabel, tc.PrimaryKey),
			})
		}

		if sc.Nullable != tc.Nullable {
			report.Issues = append(report.Issues, Issue{
				Type:    IssueNullabilityMismatch,
				Table:   src.Name,
				Column:  sc.Name,
				Message: fmt.Sprintf("Nullability mismatch on %s.%s: %s nullable=%v, %s nullable=%v", src.Name, sc.Name, srcLabel, sc.Nullable, tgtLabel, tc.Nullable),
			})
		}
	}

	for key, tc := range tgtCols {
		if _, ok := srcCols[key]; !ok {
			report.Issues = append(report.Issues, Issue{
				Type:    IssueMissingColumnInSource,
				Table:   tgt.Name,
				Column:  tc.Name,
				Message: fmt.Sprintf("Column %s.%s exists in %s but is missing from %s", tgt.Name, tc.Name, tgtLabel, srcLabel),
			})
		}
	}
}

func compareRelationships(src, tgt *schema.Schema, report *Report) {
	srcRels := relationshipSet(src)
	tgtRels := relationshipSet(tgt)

	for key, r := range srcRels {
		if _, ok := tgtRels[key]; !ok {
			// Only flag if both tables actually exist in target (otherwise missing table already reports it).
			if tgt.FindTable(r.FromTable) != nil && tgt.FindTable(r.ToTable) != nil {
				report.Issues = append(report.Issues, Issue{
					Type:    IssueForeignKeyMismatch,
					Table:   r.ToTable,
					Column:  r.ToColumn,
					Message: fmt.Sprintf("Relationship %s.%s -> %s.%s in %s is missing in %s", r.ToTable, r.ToColumn, r.FromTable, r.FromColumn, src.Source, tgt.Source),
				})
			}
		}
	}
	for key, r := range tgtRels {
		if _, ok := srcRels[key]; !ok {
			if src.FindTable(r.FromTable) != nil && src.FindTable(r.ToTable) != nil {
				report.Issues = append(report.Issues, Issue{
					Type:    IssueForeignKeyMismatch,
					Table:   r.ToTable,
					Column:  r.ToColumn,
					Message: fmt.Sprintf("Relationship %s.%s -> %s.%s in %s is missing in %s", r.ToTable, r.ToColumn, r.FromTable, r.FromColumn, tgt.Source, src.Source),
				})
			}
		}
	}
}

func relationshipSet(s *schema.Schema) map[string]*schema.Relationship {
	out := make(map[string]*schema.Relationship, len(s.Relationships))
	for _, r := range s.Relationships {
		if r.Cardinality == schema.CardinalityManyToMany {
			continue
		}
		key := strings.ToLower(fmt.Sprintf("%s.%s->%s.%s", r.ToTable, r.ToColumn, r.FromTable, r.FromColumn))
		out[key] = r
	}
	return out
}

// ToWarnings converts reconciliation issues into schema.Warning entries.
func (r *Report) ToWarnings() []schema.Warning {
	warnings := make([]schema.Warning, 0, len(r.Issues))
	for _, issue := range r.Issues {
		warnings = append(warnings, schema.Warning{
			Code:     "RECONCILE_" + strings.ToUpper(string(issue.Type)),
			Severity: schema.SeverityWarn,
			Message:  issue.Message,
		})
	}
	return warnings
}
