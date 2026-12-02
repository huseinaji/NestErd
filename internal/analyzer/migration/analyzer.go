package migration

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/nesterd/nester/internal/analyzer/ast"
	"github.com/nesterd/nester/internal/relationship"
	"github.com/nesterd/nester/internal/schema"
)

// Analyzer parses Sequelize CLI and Umzug migrations chronologically using Tree-sitter AST.
type Analyzer struct {
	RootDir string
}

// NewAnalyzer creates a migration Analyzer rooted at rootDir.
func NewAnalyzer(rootDir string) *Analyzer {
	return &Analyzer{RootDir: rootDir}
}

// Analyze replays `up` migration operations across sorted migration files into schema.Schema.
func (a *Analyzer) Analyze(projectName string, files []string) (*schema.Schema, error) {
	s := schema.NewSchema(projectName, "migrations")

	sorted := append([]string{}, files...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return filepath.Base(sorted[i]) < filepath.Base(sorted[j])
	})

	for _, file := range sorted {
		absPath, err := filepath.Abs(file)
		if err != nil {
			absPath = file
		}
		relPath := file
		if a.RootDir != "" {
			if r, relErr := filepath.Rel(a.RootDir, absPath); relErr == nil {
				relPath = filepath.ToSlash(r)
			}
		}

		src, err := os.ReadFile(absPath)
		if err != nil {
			s.Warnings = append(s.Warnings, schema.Warning{
				Code:     "MIGRATION_READ_ERROR",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Message:  fmt.Sprintf("Could not read migration file: %v", err),
			})
			continue
		}

		parsed, err := ast.ParseSource(absPath, src)
		if err != nil {
			s.Warnings = append(s.Warnings, schema.Warning{
				Code:     "MIGRATION_PARSE_ERROR",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Message:  fmt.Sprintf("Failed to parse migration file AST: %v", err),
			})
			continue
		}

		root := parsed.Tree.RootNode()
		if root.HasError() {
			s.Warnings = append(s.Warnings, schema.Warning{
				Code:     "MIGRATION_SYNTAX_ERROR",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Message:  "Migration file contains syntax errors; partial analysis attempted.",
				Hint:     "Verify TypeScript/JavaScript syntax or use database introspection (--source database).",
			})
		}

		a.analyzeFile(s, root, parsed.Source, relPath)
		parsed.Close()
	}

	relationship.Resolve(s, nil)
	s.Normalize()
	return s, nil
}

type upFunction struct {
	Body               *sitter.Node
	QueryInterfaceName string
}

func (a *Analyzer) analyzeFile(s *schema.Schema, root *sitter.Node, src []byte, relPath string) {
	ups := findUpFunctions(root, src)
	if len(ups) == 0 {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "MIGRATION_NO_UP_FOUND",
			Severity: schema.SeverityInfo,
			File:     relPath,
			Message:  "No `up` migration function detected in file.",
		})
		return
	}

	for _, up := range ups {
		qiName := up.QueryInterfaceName
		if qiName == "" {
			qiName = "queryInterface"
		}
		a.walkBlock(s, up.Body, src, relPath, qiName)
	}
}

func (a *Analyzer) walkBlock(s *schema.Schema, node *sitter.Node, src []byte, relPath, qiName string) {
	if node == nil {
		return
	}

	for _, ch := range ast.NamedChildren(node) {
		switch ch.Type() {
		case "for_statement", "for_in_statement", "while_statement", "do_statement":
			s.Warnings = append(s.Warnings, schema.Warning{
				Code:     "MIGRATION_DYNAMIC_LOOP",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Line:     ast.Line(ch),
				Message:  "Dynamic loop detected in migration; static analysis cannot execute loop iterations.",
				Hint:     "Use database introspection (--source database) or execute migrations against an isolated temporary database for full accuracy.",
			})
			// Still inspect inside the loop for static table discoveries if helpful, or avoid partial mutations.
			continue
		case "expression_statement", "lexical_declaration", "variable_declaration", "return_statement", "await_expression", "statement_block", "if_statement", "try_statement":
			a.inspectSubtreeCalls(s, ch, src, relPath, qiName)
		default:
			a.inspectSubtreeCalls(s, ch, src, relPath, qiName)
		}
	}
}

func (a *Analyzer) inspectSubtreeCalls(s *schema.Schema, node *sitter.Node, src []byte, relPath, qiName string) {
	if node == nil {
		return
	}
	if node.Type() == "for_statement" || node.Type() == "for_in_statement" || node.Type() == "while_statement" || node.Type() == "do_statement" {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "MIGRATION_DYNAMIC_LOOP",
			Severity: schema.SeverityWarn,
			File:     relPath,
			Line:     ast.Line(node),
			Message:  "Dynamic loop detected in migration; iterations are skipped during static analysis.",
			Hint:     "Use database introspection (--source database) or run migrations in an isolated temporary database.",
		})
		return
	}

	if node.Type() == "call_expression" {
		handled := a.handleCallExpression(s, node, src, relPath, qiName)
		if handled {
			return
		}
	}

	for _, ch := range ast.NamedChildren(node) {
		a.inspectSubtreeCalls(s, ch, src, relPath, qiName)
	}
}

func (a *Analyzer) handleCallExpression(s *schema.Schema, callNode *sitter.Node, src []byte, relPath, qiName string) bool {
	fnNode := callNode.ChildByFieldName("function")
	if fnNode == nil {
		return false
	}

	// Detect `.forEach(...)` / `.map(...)` dynamic iterations.
	if fnNode.Type() == "member_expression" {
		objNode := fnNode.ChildByFieldName("object")
		propNode := fnNode.ChildByFieldName("property")
		propName := ast.Text(propNode, src)
		objText := ast.Text(objNode, src)

		if propName == "forEach" || propName == "map" {
			// Check if queryInterface appears inside the callback.
			if strings.Contains(ast.Text(callNode, src), qiName+".") {
				s.Warnings = append(s.Warnings, schema.Warning{
					Code:     "MIGRATION_DYNAMIC_ITERATION",
					Severity: schema.SeverityWarn,
					File:     relPath,
					Line:     ast.Line(callNode),
					Message:  fmt.Sprintf("Dynamic %s() migration pattern detected.", propName),
					Hint:     "Static migration analysis cannot evaluate runtime array iterations. Use database introspection (--source database) or an isolated temporary DB.",
				})
				return true
			}
		}

		// Raw SQL execution via queryInterface.sequelize.query(...)
		if propName == "query" && (strings.HasSuffix(objText, "sequelize") || objText == qiName) {
			s.Warnings = append(s.Warnings, schema.Warning{
				Code:     "MIGRATION_RAW_SQL",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Line:     ast.Line(callNode),
				Message:  "Raw SQL query detected in migration; DDL changes inside raw SQL strings are not statically applied.",
				Hint:     "Use database introspection (--source database) or execute migrations in an isolated temporary database to capture raw SQL DDL.",
			})
			return true
		}

		// Match `queryInterface.<method>(...)` or `context.<method>(...)`
		if objText == qiName || objText == "queryInterface" || objText == "context" {
			args := ast.CallArgs(callNode)
			switch propName {
			case "createTable":
				a.applyCreateTable(s, args, src, relPath, ast.Line(callNode))
				return true
			case "dropTable":
				a.applyDropTable(s, args, src, relPath, ast.Line(callNode))
				return true
			case "renameTable":
				a.applyRenameTable(s, args, src, relPath, ast.Line(callNode))
				return true
			case "addColumn":
				a.applyAddColumn(s, args, src, relPath, ast.Line(callNode))
				return true
			case "removeColumn":
				a.applyRemoveColumn(s, args, src, relPath, ast.Line(callNode))
				return true
			case "changeColumn":
				a.applyChangeColumn(s, args, src, relPath, ast.Line(callNode))
				return true
			case "renameColumn":
				a.applyRenameColumn(s, args, src, relPath, ast.Line(callNode))
				return true
			case "addConstraint":
				a.applyAddConstraint(s, args, src, relPath, ast.Line(callNode))
				return true
			case "removeConstraint":
				a.applyRemoveConstraint(s, args, src, relPath, ast.Line(callNode))
				return true
			case "addIndex":
				a.applyAddIndex(s, args, src, relPath, ast.Line(callNode))
				return true
			case "removeIndex":
				a.applyRemoveIndex(s, args, src, relPath, ast.Line(callNode))
				return true
			}
		}
	}

	// Detect helper function calls that receive queryInterface as an argument (e.g., `addAuditColumns(queryInterface, 'users')`).
	if fnNode.Type() == "identifier" {
		for _, arg := range ast.CallArgs(callNode) {
			if ast.Text(arg, src) == qiName {
				s.Warnings = append(s.Warnings, schema.Warning{
					Code:     "MIGRATION_DYNAMIC_HELPER",
					Severity: schema.SeverityWarn,
					File:     relPath,
					Line:     ast.Line(callNode),
					Message:  fmt.Sprintf("Custom helper function %q receives %s; cross-function migration helpers are not statically inlined.", ast.Text(fnNode, src), qiName),
					Hint:     "Use database introspection (--source database) or execute migrations in an isolated temporary database for full accuracy.",
				})
				return true
			}
		}
	}

	return false
}

func (a *Analyzer) applyCreateTable(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	tableName, ok := extractTableNameArg(args[0], src)
	if !ok {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "MIGRATION_DYNAMIC_TABLE_NAME",
			Severity: schema.SeverityWarn,
			File:     relPath,
			Line:     line,
			Message:  fmt.Sprintf("Dynamic table name expression %q in createTable could not be resolved statically.", ast.Text(args[0], src)),
			Hint:     "Use database introspection (--source database) or execute migrations in an isolated temporary database.",
		})
		return
	}

	colsObj := args[1]
	if colsObj.Type() != "object" {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "MIGRATION_DYNAMIC_SCHEMA_OBJECT",
			Severity: schema.SeverityWarn,
			File:     relPath,
			Line:     line,
			Message:  fmt.Sprintf("Non-literal column definition %q in createTable(%q) could not be resolved statically.", ast.Text(colsObj, src), tableName),
			Hint:     "Use database introspection (--source database) or execute migrations in an isolated temporary database.",
		})
		return
	}

	if ast.HasSpreadElements(colsObj) {
		s.Warnings = append(s.Warnings, schema.Warning{
			Code:     "MIGRATION_SPREAD_COLUMNS",
			Severity: schema.SeverityWarn,
			File:     relPath,
			Line:     line,
			Message:  fmt.Sprintf("Spread syntax (...) detected in createTable(%q); spread-in columns may be omitted.", tableName),
			Hint:     "Use database introspection (--source database) or execute migrations in an isolated temporary database.",
		})
	}

	tbl := s.FindTable(tableName)
	if tbl == nil {
		tbl = &schema.Table{
			Name:       tableName,
			SourceFile: relPath,
			Columns:    make([]*schema.Column, 0),
		}
		s.UpsertTable(tbl)
	}

	for _, ch := range ast.NamedChildren(colsObj) {
		if ch.Type() != "pair" {
			continue
		}
		keyNode := ch.ChildByFieldName("key")
		valNode := ch.ChildByFieldName("value")
		if keyNode == nil || valNode == nil {
			continue
		}
		colName := ast.Unquote(ast.Text(keyNode, src))
		col := parseMigrationColumn(colName, valNode, src)
		tbl.UpsertColumn(col)
	}
}

func (a *Analyzer) applyDropTable(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 1 {
		return
	}
	tableName, ok := extractTableNameArg(args[0], src)
	if !ok {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "dropTable", ast.Text(args[0], src)))
		return
	}
	s.RemoveTable(tableName)
}

func (a *Analyzer) applyRenameTable(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	oldName, ok1 := extractTableNameArg(args[0], src)
	newName, ok2 := extractTableNameArg(args[1], src)
	if !ok1 || !ok2 {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "renameTable", ast.Text(args[0], src)))
		return
	}
	if tbl := s.FindTable(oldName); tbl != nil {
		tbl.Name = newName
	}
}

func (a *Analyzer) applyAddColumn(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 3 {
		return
	}
	tableName, ok1 := extractTableNameArg(args[0], src)
	colName, ok2 := ast.ParseStringLiteral(args[1], src)
	if !ok1 || !ok2 {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "addColumn", ast.Text(args[0], src)))
		return
	}
	tbl := ensureTable(s, tableName, relPath)
	col := parseMigrationColumn(colName, args[2], src)
	tbl.UpsertColumn(col)
}

func (a *Analyzer) applyRemoveColumn(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	tableName, ok1 := extractTableNameArg(args[0], src)
	colName, ok2 := ast.ParseStringLiteral(args[1], src)
	if !ok1 || !ok2 {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "removeColumn", ast.Text(args[0], src)))
		return
	}
	if tbl := s.FindTable(tableName); tbl != nil {
		for i, c := range tbl.Columns {
			if strings.EqualFold(c.Name, colName) {
				tbl.Columns = append(tbl.Columns[:i], tbl.Columns[i+1:]...)
				break
			}
		}
	}
}

func (a *Analyzer) applyChangeColumn(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 3 {
		return
	}
	tableName, ok1 := extractTableNameArg(args[0], src)
	colName, ok2 := ast.ParseStringLiteral(args[1], src)
	if !ok1 || !ok2 {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "changeColumn", ast.Text(args[0], src)))
		return
	}
	tbl := ensureTable(s, tableName, relPath)
	updated := parseMigrationColumn(colName, args[2], src)
	if existing := tbl.FindColumn(colName); existing != nil {
		if updated.References == nil && existing.References != nil {
			updated.References = existing.References
		}
	}
	tbl.UpsertColumn(updated)
}

func (a *Analyzer) applyRenameColumn(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 3 {
		return
	}
	tableName, ok1 := extractTableNameArg(args[0], src)
	oldCol, ok2 := ast.ParseStringLiteral(args[1], src)
	newCol, ok3 := ast.ParseStringLiteral(args[2], src)
	if !ok1 || !ok2 || !ok3 {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "renameColumn", ast.Text(args[0], src)))
		return
	}
	if tbl := s.FindTable(tableName); tbl != nil {
		if c := tbl.FindColumn(oldCol); c != nil {
			c.Name = newCol
		}
	}
}

func (a *Analyzer) applyAddConstraint(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	tableName, ok := extractTableNameArg(args[0], src)
	if !ok || args[1].Type() != "object" {
		s.Warnings = append(s.Warnings, dynamicNameWarning(relPath, line, "addConstraint", ast.Text(args[0], src)))
		return
	}
	tbl := ensureTable(s, tableName, relPath)
	props := ast.ObjectProps(args[1], src)

	con := &schema.Constraint{}
	if v, ok := props["name"]; ok {
		if name, ok := ast.ParseStringLiteral(v, src); ok {
			con.Name = name
		}
	}
	if v, ok := props["type"]; ok {
		if t, ok := ast.ParseStringLiteral(v, src); ok {
			con.Type = strings.ToUpper(t)
		}
	}
	if v, ok := props["fields"]; ok && v.Type() == "array" {
		for _, item := range ast.ArrayItems(v) {
			if col, ok := ast.ParseStringLiteral(item, src); ok {
				con.Columns = append(con.Columns, col)
			}
		}
	}
	if v, ok := props["references"]; ok && v.Type() == "object" {
		rprops := ast.ObjectProps(v, src)
		if rt, ok := rprops["table"]; ok {
			if refTable, ok := extractTableNameArg(rt, src); ok {
				con.RefTable = refTable
			}
		}
		if rf, ok := rprops["field"]; ok {
			if refCol, ok := ast.ParseStringLiteral(rf, src); ok {
				con.RefColumns = append(con.RefColumns, refCol)
			}
		}
		if rfs, ok := rprops["fields"]; ok && rfs.Type() == "array" {
			for _, item := range ast.ArrayItems(rfs) {
				if refCol, ok := ast.ParseStringLiteral(item, src); ok {
					con.RefColumns = append(con.RefColumns, refCol)
				}
			}
		}
	}
	if v, ok := props["onDelete"]; ok {
		if od, ok := ast.ParseStringLiteral(v, src); ok {
			con.OnDelete = strings.ToUpper(od)
		}
	}
	if v, ok := props["onUpdate"]; ok {
		if ou, ok := ast.ParseStringLiteral(v, src); ok {
			con.OnUpdate = strings.ToUpper(ou)
		}
	}

	if strings.EqualFold(con.Type, "UNIQUE") && len(con.Columns) == 1 {
		if col := tbl.FindColumn(con.Columns[0]); col != nil {
			col.Unique = true
		}
	}
	if strings.EqualFold(con.Type, "PRIMARY KEY") {
		for _, cname := range con.Columns {
			if col := tbl.FindColumn(cname); col != nil {
				col.PrimaryKey = true
				col.Nullable = false
			}
		}
	}

	tbl.Constraints = append(tbl.Constraints, con)
}

func (a *Analyzer) applyRemoveConstraint(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	tableName, ok1 := extractTableNameArg(args[0], src)
	conName, ok2 := ast.ParseStringLiteral(args[1], src)
	if !ok1 || !ok2 {
		return
	}
	if tbl := s.FindTable(tableName); tbl != nil {
		for i, c := range tbl.Constraints {
			if c.Name == conName {
				tbl.Constraints = append(tbl.Constraints[:i], tbl.Constraints[i+1:]...)
				break
			}
		}
	}
}

func (a *Analyzer) applyAddIndex(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	tableName, ok := extractTableNameArg(args[0], src)
	if !ok {
		return
	}
	tbl := ensureTable(s, tableName, relPath)
	idx := &schema.Index{}

	if args[1].Type() == "array" {
		for _, item := range ast.ArrayItems(args[1]) {
			if c, ok := ast.ParseStringLiteral(item, src); ok {
				idx.Columns = append(idx.Columns, c)
			}
		}
		if len(args) > 2 && args[2].Type() == "object" {
			applyIndexOptions(idx, args[2], src)
		}
	} else if args[1].Type() == "object" {
		applyIndexOptions(idx, args[1], src)
	}

	if len(idx.Columns) > 0 {
		if idx.Unique && len(idx.Columns) == 1 {
			if c := tbl.FindColumn(idx.Columns[0]); c != nil {
				c.Unique = true
			}
		}
		tbl.Indexes = append(tbl.Indexes, idx)
	}
}

func applyIndexOptions(idx *schema.Index, obj *sitter.Node, src []byte) {
	props := ast.ObjectProps(obj, src)
	if v, ok := props["name"]; ok {
		if n, ok := ast.ParseStringLiteral(v, src); ok {
			idx.Name = n
		}
	}
	if v, ok := props["unique"]; ok {
		if b, ok := ast.ParseBoolLiteral(v, src); ok {
			idx.Unique = b
		}
	}
	if v, ok := props["type"]; ok {
		if t, ok := ast.ParseStringLiteral(v, src); ok {
			idx.Type = t
		}
	}
	if v, ok := props["fields"]; ok && v.Type() == "array" {
		for _, item := range ast.ArrayItems(v) {
			if c, ok := ast.ParseStringLiteral(item, src); ok {
				idx.Columns = append(idx.Columns, c)
			} else if item.Type() == "object" {
				ip := ast.ObjectProps(item, src)
				if nameNode, ok := ip["name"]; ok {
					if c, ok := ast.ParseStringLiteral(nameNode, src); ok {
						idx.Columns = append(idx.Columns, c)
					}
				}
			}
		}
	}
}

func (a *Analyzer) applyRemoveIndex(s *schema.Schema, args []*sitter.Node, src []byte, relPath string, line int) {
	if len(args) < 2 {
		return
	}
	tableName, ok1 := extractTableNameArg(args[0], src)
	idxName, ok2 := ast.ParseStringLiteral(args[1], src)
	if !ok1 || !ok2 {
		return
	}
	if tbl := s.FindTable(tableName); tbl != nil {
		for i, idx := range tbl.Indexes {
			if idx.Name == idxName {
				tbl.Indexes = append(tbl.Indexes[:i], tbl.Indexes[i+1:]...)
				break
			}
		}
	}
}

func parseMigrationColumn(name string, valNode *sitter.Node, src []byte) *schema.Column {
	col := &schema.Column{
		Name:     name,
		Nullable: true, // Sequelize default
	}

	if valNode.Type() != "object" {
		col.RawType = ast.Text(valNode, src)
		col.Type = schema.NormalizeType(col.RawType)
		return col
	}

	props := ast.ObjectProps(valNode, src)
	if v, ok := props["type"]; ok {
		col.RawType = ast.Text(v, src)
		col.Type = schema.NormalizeType(col.RawType)
	} else {
		col.Type = "unknown"
	}

	if v, ok := props["primaryKey"]; ok {
		if b, ok := ast.ParseBoolLiteral(v, src); ok && b {
			col.PrimaryKey = true
			col.Nullable = false
		}
	}
	if v, ok := props["autoIncrement"]; ok {
		if b, ok := ast.ParseBoolLiteral(v, src); ok {
			col.AutoIncrement = b
		}
	}
	if v, ok := props["allowNull"]; ok {
		if b, ok := ast.ParseBoolLiteral(v, src); ok {
			col.Nullable = b
		}
	}
	if v, ok := props["unique"]; ok {
		if b, ok := ast.ParseBoolLiteral(v, src); ok {
			col.Unique = b
		} else if s, ok := ast.ParseStringLiteral(v, src); ok {
			col.Unique = true
			col.UniqueGroup = s
		}
	}
	if v, ok := props["defaultValue"]; ok {
		col.DefaultValue = strings.TrimSpace(ast.Text(v, src))
	}
	if v, ok := props["comment"]; ok {
		if c, ok := ast.ParseStringLiteral(v, src); ok {
			col.Comment = c
		}
	}
	if v, ok := props["references"]; ok && v.Type() == "object" {
		rprops := ast.ObjectProps(v, src)
		ref := &schema.ForeignKeyRef{}
		if m, ok := rprops["model"]; ok {
			if tbl, ok := extractTableNameArg(m, src); ok {
				ref.Table = tbl
			}
		} else if t, ok := rprops["table"]; ok {
			if tbl, ok := extractTableNameArg(t, src); ok {
				ref.Table = tbl
			}
		}
		if k, ok := rprops["key"]; ok {
			if keyName, ok := ast.ParseStringLiteral(k, src); ok {
				ref.Column = keyName
			}
		}
		if od, ok := props["onDelete"]; ok {
			if s, ok := ast.ParseStringLiteral(od, src); ok {
				ref.OnDelete = strings.ToUpper(s)
			}
		}
		if ou, ok := props["onUpdate"]; ok {
			if s, ok := ast.ParseStringLiteral(ou, src); ok {
				ref.OnUpdate = strings.ToUpper(s)
			}
		}
		if ref.Table != "" {
			col.References = ref
		}
	}

	return col
}

func extractTableNameArg(node *sitter.Node, src []byte) (string, bool) {
	if s, ok := ast.ParseStringLiteral(node, src); ok && s != "" {
		return s, true
	}
	if node != nil && node.Type() == "object" {
		props := ast.ObjectProps(node, src)
		if tn, ok := props["tableName"]; ok {
			return ast.ParseStringLiteral(tn, src)
		}
	}
	return "", false
}

func ensureTable(s *schema.Schema, name, relPath string) *schema.Table {
	if tbl := s.FindTable(name); tbl != nil {
		return tbl
	}
	tbl := &schema.Table{
		Name:       name,
		SourceFile: relPath,
		Columns:    make([]*schema.Column, 0),
	}
	s.UpsertTable(tbl)
	return tbl
}

func dynamicNameWarning(relPath string, line int, op, expr string) schema.Warning {
	return schema.Warning{
		Code:     "MIGRATION_DYNAMIC_ARGUMENT",
		Severity: schema.SeverityWarn,
		File:     relPath,
		Line:     line,
		Message:  fmt.Sprintf("Dynamic argument %q in %s() could not be resolved statically.", expr, op),
		Hint:     "Use database introspection (--source database) or execute migrations in an isolated temporary database.",
	}
}

func findUpFunctions(root *sitter.Node, src []byte) []upFunction {
	var results []upFunction

	// 1. Named function declarations (`export async function up(queryInterface, Sequelize) { ... }`)
	for _, fn := range ast.FindDescendants(root, "function_declaration") {
		nameNode := fn.ChildByFieldName("name")
		if nameNode != nil && ast.Text(nameNode, src) == "up" {
			results = append(results, upFunction{
				Body:               fn.ChildByFieldName("body"),
				QueryInterfaceName: firstParamName(fn, src),
			})
		}
	}

	// 2. Variable declarations (`export const up = async (queryInterface) => { ... }`)
	for _, vd := range ast.FindDescendants(root, "variable_declarator") {
		nameNode := vd.ChildByFieldName("name")
		valNode := vd.ChildByFieldName("value")
		if nameNode != nil && ast.Text(nameNode, src) == "up" && valNode != nil {
			if valNode.Type() == "arrow_function" || valNode.Type() == "function_expression" || valNode.Type() == "function" {
				results = append(results, upFunction{
					Body:               valNode.ChildByFieldName("body"),
					QueryInterfaceName: firstParamName(valNode, src),
				})
			}
		}
	}

	// 3. Object property/method (`module.exports = { async up(queryInterface) { ... } }` or `{ up: async (qi) => { ... } }`)
	for _, md := range ast.FindDescendants(root, "method_definition") {
		nameNode := md.ChildByFieldName("name")
		if nameNode != nil && ast.Text(nameNode, src) == "up" {
			results = append(results, upFunction{
				Body:               md.ChildByFieldName("body"),
				QueryInterfaceName: firstParamName(md, src),
			})
		}
	}
	for _, pair := range ast.FindDescendants(root, "pair") {
		keyNode := pair.ChildByFieldName("key")
		valNode := pair.ChildByFieldName("value")
		if keyNode != nil && ast.Unquote(ast.Text(keyNode, src)) == "up" && valNode != nil {
			if valNode.Type() == "arrow_function" || valNode.Type() == "function_expression" || valNode.Type() == "function" {
				results = append(results, upFunction{
					Body:               valNode.ChildByFieldName("body"),
					QueryInterfaceName: firstParamName(valNode, src),
				})
			}
		}
	}

	return results
}

func firstParamName(fnNode *sitter.Node, src []byte) string {
	paramsNode := fnNode.ChildByFieldName("parameters")
	if paramsNode == nil {
		for _, ch := range ast.NamedChildren(fnNode) {
			if ch.Type() == "formal_parameters" {
				paramsNode = ch
				break
			}
		}
	}
	if paramsNode == nil {
		return "queryInterface"
	}

	for _, p := range ast.NamedChildren(paramsNode) {
		switch p.Type() {
		case "identifier":
			return ast.Text(p, src)
		case "required_parameter", "optional_parameter":
			if pat := p.ChildByFieldName("pattern"); pat != nil {
				return ast.Text(pat, src)
			}
			for _, pch := range ast.NamedChildren(p) {
				if pch.Type() == "identifier" {
					return ast.Text(pch, src)
				}
			}
		case "object_pattern":
			// Umzug v3 style: up({ context: queryInterface })
			for _, prop := range ast.NamedChildren(p) {
				if prop.Type() == "pair_pattern" {
					if val := prop.ChildByFieldName("value"); val != nil {
						return ast.Text(val, src)
					}
				}
				if prop.Type() == "shorthand_property_identifier_pattern" {
					return ast.Text(prop, src)
				}
			}
		}
	}
	return "queryInterface"
}
