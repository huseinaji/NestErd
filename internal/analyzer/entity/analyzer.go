package entity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/nesterd/nester/internal/analyzer/ast"
	"github.com/nesterd/nester/internal/relationship"
	"github.com/nesterd/nester/internal/schema"
)

type importTarget struct {
	ResolvedFile string
	ExportName   string
}

type parsedModel struct {
	ClassName         string
	TableName         string
	ExplicitTableName bool
	FilePath          string
	RelPath           string
	Timestamps        bool
	Underscored       bool
	Paranoid          bool
	Imports           map[string]importTarget
	Columns           []*parsedColumn
	Indexes           []*schema.Index
	Associations      []*parsedAssociation
}

type parsedColumn struct {
	Column       *schema.Column
	ForeignModel string
	ExplicitNull bool
}

type parsedAssociation struct {
	Kind         string
	TargetModel  string
	ThroughModel string
	ThroughTable string
	ForeignKey   string
	OtherKey     string
	SourceKey    string
	TargetKey    string
	PropertyName string
	Line         int
}

type decoratorCall struct {
	Name string
	Args []*sitter.Node
	Line int
}

// Analyzer parses TypeScript files using Tree-sitter to extract sequelize-typescript models.
type Analyzer struct {
	RootDir string
}

// NewAnalyzer creates an entity Analyzer rooted at rootDir.
func NewAnalyzer(rootDir string) *Analyzer {
	return &Analyzer{RootDir: rootDir}
}

// Analyze parses the supplied TypeScript model files into an intermediate schema.Schema.
func (a *Analyzer) Analyze(projectName string, files []string) (*schema.Schema, error) {
	s := schema.NewSchema(projectName, "entities")

	var models []*parsedModel
	byFileAndClass := make(map[string]map[string]*parsedModel)
	byClassName := make(map[string]*parsedModel)

	// Pass 1: Parse every model file independently into parsedModel AST summaries.
	for _, file := range files {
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
				Code:     "ENTITY_READ_ERROR",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Message:  fmt.Sprintf("Could not read entity file: %v", err),
			})
			continue
		}

		parsed, err := ast.ParseSource(absPath, src)
		if err != nil {
			s.Warnings = append(s.Warnings, schema.Warning{
				Code:     "ENTITY_PARSE_ERROR",
				Severity: schema.SeverityWarn,
				File:     relPath,
				Message:  fmt.Sprintf("Failed to parse TypeScript AST: %v", err),
			})
			continue
		}

		fileModels, warns := a.extractModelsFromTree(parsed.Tree.RootNode(), parsed.Source, absPath, relPath)
		parsed.Close()
		s.Warnings = append(s.Warnings, warns...)

		for _, pm := range fileModels {
			models = append(models, pm)
			if byFileAndClass[absPath] == nil {
				byFileAndClass[absPath] = make(map[string]*parsedModel)
			}
			byFileAndClass[absPath][pm.ClassName] = pm
			// Store default export shortcut when a file contains a model.
			if _, exists := byFileAndClass[absPath]["default"]; !exists {
				byFileAndClass[absPath]["default"] = pm
			}
			if _, exists := byClassName[pm.ClassName]; !exists {
				byClassName[pm.ClassName] = pm
			}
		}
	}

	resolveModel := func(from *parsedModel, symbol string) *parsedModel {
		if symbol == "" {
			return nil
		}
		if imp, ok := from.Imports[symbol]; ok {
			if fileMap, ok := byFileAndClass[imp.ResolvedFile]; ok {
				if target, ok := fileMap[imp.ExportName]; ok {
					return target
				}
				if target, ok := fileMap["default"]; ok {
					return target
				}
			}
		}
		// Check same-file classes
		if fileMap, ok := byFileAndClass[from.FilePath]; ok {
			if target, ok := fileMap[symbol]; ok {
				return target
			}
		}
		return byClassName[symbol]
	}

	// Pass 2: Convert parsedModels to schema.Tables and resolve cross-file / circular references.
	var rawAssocs []relationship.RawAssociation
	for _, pm := range models {
		tbl := &schema.Table{
			Name:        pm.TableName,
			ModelName:   pm.ClassName,
			SourceFile:  pm.RelPath,
			Columns:     make([]*schema.Column, 0, len(pm.Columns)),
			Indexes:     pm.Indexes,
			Timestamps:  &pm.Timestamps,
			Underscored: pm.Underscored,
			Paranoid:    pm.Paranoid,
		}

		hasPK := false
		hasCreatedAt := false
		hasUpdatedAt := false
		hasDeletedAt := false

		for _, pc := range pm.Columns {
			col := pc.Column
			if col.PrimaryKey {
				hasPK = true
			}
			lowerName := strings.ToLower(col.Name)
			if lowerName == "createdat" || lowerName == "created_at" {
				hasCreatedAt = true
			}
			if lowerName == "updatedat" || lowerName == "updated_at" {
				hasUpdatedAt = true
			}
			if lowerName == "deletedat" || lowerName == "deleted_at" {
				hasDeletedAt = true
			}

			if pc.ForeignModel != "" {
				targetModel := resolveModel(pm, pc.ForeignModel)
				targetTable := schema.DefaultTableName(pc.ForeignModel, pm.Underscored)
				targetPK := "id"
				if targetModel != nil {
					targetTable = targetModel.TableName
					for _, tc := range targetModel.Columns {
						if tc.Column.PrimaryKey {
							targetPK = tc.Column.Name
							break
						}
					}
				}
				col.References = &schema.ForeignKeyRef{
					Table:  targetTable,
					Column: targetPK,
				}
			}

			tbl.UpsertColumn(col)
		}

		// Sequelize automatically adds an integer auto-increment `id` primary key if none is specified.
		if !hasPK {
			idCol := &schema.Column{
				Name:          "id",
				PropertyName:  "id",
				Type:          "integer",
				RawType:       "INTEGER",
				PrimaryKey:    true,
				AutoIncrement: true,
				Nullable:      false,
			}
			tbl.Columns = append([]*schema.Column{idCol}, tbl.Columns...)
		}

		// Add implicit Sequelize timestamps if enabled (default: true).
		if pm.Timestamps {
			createdName := "createdAt"
			updatedName := "updatedAt"
			deletedName := "deletedAt"
			if pm.Underscored {
				createdName = "created_at"
				updatedName = "updated_at"
				deletedName = "deleted_at"
			}
			if !hasCreatedAt {
				tbl.UpsertColumn(&schema.Column{
					Name:     createdName,
					Type:     "timestamp",
					Nullable: false,
				})
			}
			if !hasUpdatedAt {
				tbl.UpsertColumn(&schema.Column{
					Name:     updatedName,
					Type:     "timestamp",
					Nullable: false,
				})
			}
			if pm.Paranoid && !hasDeletedAt {
				tbl.UpsertColumn(&schema.Column{
					Name:     deletedName,
					Type:     "timestamp",
					Nullable: true,
				})
			}
		}

		s.UpsertTable(tbl)

		for _, pa := range pm.Associations {
			targetTable := ""
			if pa.TargetModel != "" {
				if tm := resolveModel(pm, pa.TargetModel); tm != nil {
					targetTable = tm.TableName
				} else {
					targetTable = schema.DefaultTableName(pa.TargetModel, pm.Underscored)
				}
			}

			throughTable := pa.ThroughTable
			if pa.ThroughModel != "" {
				if thm := resolveModel(pm, pa.ThroughModel); thm != nil {
					throughTable = thm.TableName
				} else {
					throughTable = schema.DefaultTableName(pa.ThroughModel, pm.Underscored)
				}
			}

			rawAssocs = append(rawAssocs, relationship.RawAssociation{
				Kind:         pa.Kind,
				SourceTable:  pm.TableName,
				SourceModel:  pm.ClassName,
				TargetTable:  targetTable,
				TargetModel:  pa.TargetModel,
				ThroughTable: throughTable,
				ThroughModel: pa.ThroughModel,
				ForeignKey:   pa.ForeignKey,
				OtherKey:     pa.OtherKey,
				SourceKey:    pa.SourceKey,
				TargetKey:    pa.TargetKey,
				PropertyName: pa.PropertyName,
				SourceFile:   pm.RelPath,
				Line:         pa.Line,
			})
		}
	}

	relationship.Resolve(s, rawAssocs)
	s.Normalize()
	return s, nil
}

func (a *Analyzer) extractModelsFromTree(root *sitter.Node, src []byte, absPath, relPath string) ([]*parsedModel, []schema.Warning) {
	var warns []schema.Warning
	imports := extractImports(root, src, absPath)

	var models []*parsedModel

	for _, top := range ast.NamedChildren(root) {
		var classNode *sitter.Node
		var classDecorators []decoratorCall

		switch top.Type() {
		case "export_statement":
			for _, ch := range ast.NamedChildren(top) {
				switch ch.Type() {
				case "decorator":
					if dc, ok := parseDecorator(ch, src); ok {
						classDecorators = append(classDecorators, dc)
					}
				case "class_declaration", "abstract_class_declaration":
					classNode = ch
				}
			}
		case "class_declaration", "abstract_class_declaration":
			classNode = top
		}

		if classNode == nil {
			continue
		}

		// Also gather decorators nested directly under class_declaration.
		for _, ch := range ast.NamedChildren(classNode) {
			if ch.Type() == "decorator" {
				if dc, ok := parseDecorator(ch, src); ok {
					classDecorators = append(classDecorators, dc)
				}
			}
		}

		pm := a.parseClassModel(classNode, classDecorators, src, absPath, relPath, imports)
		if pm != nil {
			models = append(models, pm)
		}
	}

	return models, warns
}

func (a *Analyzer) parseClassModel(
	classNode *sitter.Node,
	classDecorators []decoratorCall,
	src []byte,
	absPath, relPath string,
	imports map[string]importTarget,
) *parsedModel {
	nameNode := classNode.ChildByFieldName("name")
	if nameNode == nil {
		return nil
	}
	className := ast.Text(nameNode, src)

	hasTableDecorator := false
	extendsModel := false

	// Inspect heritage clause (`extends Model<...>`)
	for _, ch := range ast.NamedChildren(classNode) {
		if ch.Type() == "class_heritage" || ch.Type() == "extends_clause" {
			heritageText := ast.Text(ch, src)
			if strings.Contains(heritageText, "Model") {
				extendsModel = true
			}
		}
	}

	pm := &parsedModel{
		ClassName:  className,
		FilePath:   absPath,
		RelPath:    relPath,
		Timestamps: true,
		Imports:    imports,
	}

	for _, dc := range classDecorators {
		if dc.Name == "Table" {
			hasTableDecorator = true
			if len(dc.Args) > 0 {
				if optsNode := dc.Args[0]; optsNode.Type() == "object" {
					props := ast.ObjectProps(optsNode, src)
					if v, ok := props["tableName"]; ok {
						if tbl, ok := ast.ParseStringLiteral(v, src); ok && tbl != "" {
							pm.TableName = tbl
							pm.ExplicitTableName = true
						}
					}
					if v, ok := props["modelName"]; ok && !pm.ExplicitTableName {
						if mn, ok := ast.ParseStringLiteral(v, src); ok && mn != "" {
							pm.TableName = schema.DefaultTableName(mn, pm.Underscored)
						}
					}
					if v, ok := props["timestamps"]; ok {
						if b, ok := ast.ParseBoolLiteral(v, src); ok {
							pm.Timestamps = b
						}
					}
					if v, ok := props["underscored"]; ok {
						if b, ok := ast.ParseBoolLiteral(v, src); ok {
							pm.Underscored = b
						}
					}
					if v, ok := props["paranoid"]; ok {
						if b, ok := ast.ParseBoolLiteral(v, src); ok {
							pm.Paranoid = b
						}
					}
					if v, ok := props["indexes"]; ok && v.Type() == "array" {
						for _, item := range ast.ArrayItems(v) {
							if idx := parseTableIndexObject(item, src); idx != nil {
								pm.Indexes = append(pm.Indexes, idx)
							}
						}
					}
				} else if tbl, ok := ast.ParseStringLiteral(dc.Args[0], src); ok && tbl != "" {
					pm.TableName = tbl
					pm.ExplicitTableName = true
				}
			}
		}
	}

	if !hasTableDecorator && !extendsModel {
		return nil
	}

	if pm.TableName == "" {
		pm.TableName = schema.DefaultTableName(className, pm.Underscored)
	}

	bodyNode := classNode.ChildByFieldName("body")
	if bodyNode == nil {
		for _, ch := range ast.NamedChildren(classNode) {
			if ch.Type() == "class_body" {
				bodyNode = ch
				break
			}
		}
	}
	if bodyNode == nil {
		return pm
	}

	var pendingDecorators []decoratorCall
	for _, member := range ast.NamedChildren(bodyNode) {
		if member.Type() == "decorator" {
			if dc, ok := parseDecorator(member, src); ok {
				pendingDecorators = append(pendingDecorators, dc)
			}
			continue
		}

		if member.Type() == "public_field_definition" || member.Type() == "field_definition" || member.Type() == "property_definition" {
			decs := append([]decoratorCall{}, pendingDecorators...)
			pendingDecorators = nil

			for _, ch := range ast.NamedChildren(member) {
				if ch.Type() == "decorator" {
					if dc, ok := parseDecorator(ch, src); ok {
						decs = append(decs, dc)
					}
				}
			}

			a.processField(pm, member, decs, src)
			continue
		}

		pendingDecorators = nil
	}

	return pm
}

func (a *Analyzer) processField(pm *parsedModel, fieldNode *sitter.Node, decs []decoratorCall, src []byte) {
	if len(decs) == 0 {
		return
	}

	nameNode := fieldNode.ChildByFieldName("name")
	if nameNode == nil {
		for _, ch := range ast.NamedChildren(fieldNode) {
			if ch.Type() == "property_identifier" || ch.Type() == "identifier" {
				nameNode = ch
				break
			}
		}
	}
	if nameNode == nil {
		return
	}
	propName := ast.Text(nameNode, src)

	// Extract TS type annotation fallback (e.g., `: string`, `: number | null`).
	tsType := ""
	typeAnn := fieldNode.ChildByFieldName("type")
	if typeAnn != nil {
		tsType = strings.TrimSpace(strings.TrimPrefix(ast.Text(typeAnn, src), ":"))
		tsType = strings.Split(tsType, "|")[0]
		tsType = strings.TrimSpace(tsType)
	}

	hasColumnLike := false
	var assocs []*parsedAssociation

	colName := propName
	if pm.Underscored {
		colName = schema.ToSnakeCase(propName)
	}

	col := &schema.Column{
		Name:         colName,
		PropertyName: propName,
		Nullable:     true, // Sequelize default unless allowNull: false or PrimaryKey
	}
	pc := &parsedColumn{Column: col}

	for _, dc := range decs {
		switch dc.Name {
		case "Column":
			hasColumnLike = true
			if len(dc.Args) > 0 {
				arg := dc.Args[0]
				if arg.Type() == "object" {
					applyColumnOptionsObject(col, arg, src)
				} else {
					col.RawType = ast.Text(arg, src)
					col.Type = schema.NormalizeType(col.RawType)
				}
			}
		case "PrimaryKey":
			hasColumnLike = true
			col.PrimaryKey = true
			col.Nullable = false
		case "AutoIncrement":
			hasColumnLike = true
			col.AutoIncrement = true
		case "AllowNull":
			hasColumnLike = true
			pc.ExplicitNull = true
			if len(dc.Args) > 0 {
				if b, ok := ast.ParseBoolLiteral(dc.Args[0], src); ok {
					col.Nullable = b
				}
			} else {
				col.Nullable = true
			}
		case "Default":
			hasColumnLike = true
			if len(dc.Args) > 0 {
				col.DefaultValue = strings.TrimSpace(ast.Text(dc.Args[0], src))
			}
		case "Unique":
			hasColumnLike = true
			col.Unique = true
			if len(dc.Args) > 0 {
				if s, ok := ast.ParseStringLiteral(dc.Args[0], src); ok {
					col.UniqueGroup = s
				}
			}
		case "Index":
			hasColumnLike = true
			idx := &schema.Index{
				Columns: []string{col.Name},
			}
			if len(dc.Args) > 0 {
				if s, ok := ast.ParseStringLiteral(dc.Args[0], src); ok {
					idx.Name = s
				} else if dc.Args[0].Type() == "object" {
					props := ast.ObjectProps(dc.Args[0], src)
					if n, ok := props["name"]; ok {
						if s, ok := ast.ParseStringLiteral(n, src); ok {
							idx.Name = s
						}
					}
					if u, ok := props["unique"]; ok {
						if b, ok := ast.ParseBoolLiteral(u, src); ok {
							idx.Unique = b
						}
					}
				}
			}
			pm.Indexes = append(pm.Indexes, idx)
		case "ForeignKey":
			hasColumnLike = true
			if len(dc.Args) > 0 {
				pc.ForeignModel = ast.ExtractArrowTargetModel(dc.Args[0], src)
			}
		case "CreatedAt", "UpdatedAt":
			hasColumnLike = true
			if col.Type == "" {
				col.Type = "timestamp"
			}
			if !pc.ExplicitNull {
				col.Nullable = false
			}
		case "DeletedAt":
			hasColumnLike = true
			if col.Type == "" {
				col.Type = "timestamp"
			}
			col.Nullable = true
		case "BelongsTo", "HasMany", "HasOne":
			pa := parseSimpleAssociation(dc, propName, src)
			if pa != nil {
				assocs = append(assocs, pa)
			}
		case "BelongsToMany":
			pa := parseBelongsToManyAssociation(dc, propName, src)
			if pa != nil {
				assocs = append(assocs, pa)
			}
		}
	}

	if hasColumnLike {
		if col.Type == "" || col.Type == "unknown" {
			if tsType != "" {
				col.Type = schema.NormalizeType(tsType)
				col.RawType = tsType
			} else {
				col.Type = "varchar(255)"
			}
		}
		if col.PrimaryKey && !pc.ExplicitNull {
			col.Nullable = false
		}
		pm.Columns = append(pm.Columns, pc)
	}

	pm.Associations = append(pm.Associations, assocs...)
}

func applyColumnOptionsObject(col *schema.Column, objNode *sitter.Node, src []byte) {
	props := ast.ObjectProps(objNode, src)
	if v, ok := props["field"]; ok {
		if f, ok := ast.ParseStringLiteral(v, src); ok && f != "" {
			col.Name = f
		}
	}
	if v, ok := props["type"]; ok {
		col.RawType = ast.Text(v, src)
		col.Type = schema.NormalizeType(col.RawType)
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
}

func parseSimpleAssociation(dc decoratorCall, propName string, src []byte) *parsedAssociation {
	if len(dc.Args) == 0 {
		return nil
	}
	pa := &parsedAssociation{
		Kind:         dc.Name,
		TargetModel:  ast.ExtractArrowTargetModel(dc.Args[0], src),
		PropertyName: propName,
		Line:         dc.Line,
	}
	if len(dc.Args) > 1 {
		opt := dc.Args[1]
		if fk, ok := ast.ParseStringLiteral(opt, src); ok {
			pa.ForeignKey = fk
		} else if opt.Type() == "object" {
			props := ast.ObjectProps(opt, src)
			if v, ok := props["foreignKey"]; ok {
				pa.ForeignKey = extractFKName(v, src)
			}
			if v, ok := props["sourceKey"]; ok {
				if s, ok := ast.ParseStringLiteral(v, src); ok {
					pa.SourceKey = s
				}
			}
			if v, ok := props["targetKey"]; ok {
				if s, ok := ast.ParseStringLiteral(v, src); ok {
					pa.TargetKey = s
				}
			}
		}
	}
	return pa
}

func parseBelongsToManyAssociation(dc decoratorCall, propName string, src []byte) *parsedAssociation {
	if len(dc.Args) < 2 {
		return nil
	}
	pa := &parsedAssociation{
		Kind:         "BelongsToMany",
		TargetModel:  ast.ExtractArrowTargetModel(dc.Args[0], src),
		PropertyName: propName,
		Line:         dc.Line,
	}

	second := dc.Args[1]
	if second.Type() == "object" {
		parseBelongsToManyOptions(pa, second, src)
	} else if s, ok := ast.ParseStringLiteral(second, src); ok {
		pa.ThroughTable = s
	} else {
		pa.ThroughModel = ast.ExtractArrowTargetModel(second, src)
	}

	if len(dc.Args) > 2 && dc.Args[2].Type() == "object" {
		parseBelongsToManyOptions(pa, dc.Args[2], src)
	} else if len(dc.Args) > 2 {
		if fk, ok := ast.ParseStringLiteral(dc.Args[2], src); ok {
			pa.ForeignKey = fk
		}
	}
	if len(dc.Args) > 3 {
		if okStr, ok := ast.ParseStringLiteral(dc.Args[3], src); ok {
			pa.OtherKey = okStr
		}
	}
	return pa
}

func parseBelongsToManyOptions(pa *parsedAssociation, obj *sitter.Node, src []byte) {
	props := ast.ObjectProps(obj, src)
	if v, ok := props["through"]; ok {
		if s, ok := ast.ParseStringLiteral(v, src); ok {
			pa.ThroughTable = s
		} else if v.Type() == "object" {
			tprops := ast.ObjectProps(v, src)
			if mod, ok := tprops["model"]; ok {
				if s, ok := ast.ParseStringLiteral(mod, src); ok {
					pa.ThroughTable = s
				} else {
					pa.ThroughModel = ast.ExtractArrowTargetModel(mod, src)
				}
			}
		} else {
			pa.ThroughModel = ast.ExtractArrowTargetModel(v, src)
		}
	}
	if v, ok := props["foreignKey"]; ok {
		pa.ForeignKey = extractFKName(v, src)
	}
	if v, ok := props["otherKey"]; ok {
		pa.OtherKey = extractFKName(v, src)
	}
	if v, ok := props["sourceKey"]; ok {
		if s, ok := ast.ParseStringLiteral(v, src); ok {
			pa.SourceKey = s
		}
	}
	if v, ok := props["targetKey"]; ok {
		if s, ok := ast.ParseStringLiteral(v, src); ok {
			pa.TargetKey = s
		}
	}
}

func extractFKName(node *sitter.Node, src []byte) string {
	if s, ok := ast.ParseStringLiteral(node, src); ok {
		return s
	}
	if node != nil && node.Type() == "object" {
		props := ast.ObjectProps(node, src)
		if n, ok := props["name"]; ok {
			if s, ok := ast.ParseStringLiteral(n, src); ok {
				return s
			}
		}
	}
	return ""
}

func parseTableIndexObject(node *sitter.Node, src []byte) *schema.Index {
	if node == nil || node.Type() != "object" {
		return nil
	}
	props := ast.ObjectProps(node, src)
	idx := &schema.Index{}
	if n, ok := props["name"]; ok {
		if s, ok := ast.ParseStringLiteral(n, src); ok {
			idx.Name = s
		}
	}
	if u, ok := props["unique"]; ok {
		if b, ok := ast.ParseBoolLiteral(u, src); ok {
			idx.Unique = b
		}
	}
	if f, ok := props["fields"]; ok && f.Type() == "array" {
		for _, item := range ast.ArrayItems(f) {
			if s, ok := ast.ParseStringLiteral(item, src); ok {
				idx.Columns = append(idx.Columns, s)
			}
		}
	}
	if len(idx.Columns) == 0 {
		return nil
	}
	return idx
}

func parseDecorator(decNode *sitter.Node, src []byte) (decoratorCall, bool) {
	children := ast.NamedChildren(decNode)
	if len(children) == 0 {
		return decoratorCall{}, false
	}
	expr := children[0]
	switch expr.Type() {
	case "identifier":
		return decoratorCall{
			Name: ast.Text(expr, src),
			Line: ast.Line(decNode),
		}, true
	case "call_expression":
		fn := expr.ChildByFieldName("function")
		if fn == nil {
			fnChildren := ast.NamedChildren(expr)
			if len(fnChildren) > 0 {
				fn = fnChildren[0]
			}
		}
		name := ast.Text(fn, src)
		if idx := strings.LastIndex(name, "."); idx != -1 {
			name = name[idx+1:]
		}
		return decoratorCall{
			Name: name,
			Args: ast.CallArgs(expr),
			Line: ast.Line(decNode),
		}, true
	}
	return decoratorCall{}, false
}

func extractImports(root *sitter.Node, src []byte, currentFile string) map[string]importTarget {
	imports := make(map[string]importTarget)
	dir := filepath.Dir(currentFile)

	for _, stmt := range ast.FindDescendants(root, "import_statement") {
		srcNode := stmt.ChildByFieldName("source")
		if srcNode == nil {
			continue
		}
		spec, ok := ast.ParseStringLiteral(srcNode, src)
		if !ok || (!strings.HasPrefix(spec, ".") && !strings.HasPrefix(spec, "/")) {
			continue
		}

		resolved := resolveTSImportPath(dir, spec)
		if resolved == "" {
			continue
		}

		// Collect named imports (`import { User, Role as R }`)
		for _, specNode := range ast.FindDescendants(stmt, "import_specifier") {
			nameNode := specNode.ChildByFieldName("name")
			aliasNode := specNode.ChildByFieldName("alias")
			if nameNode == nil {
				children := ast.NamedChildren(specNode)
				if len(children) > 0 {
					nameNode = children[0]
				}
				if len(children) > 1 {
					aliasNode = children[1]
				}
			}
			if nameNode == nil {
				continue
			}
			orig := ast.Text(nameNode, src)
			local := orig
			if aliasNode != nil {
				local = ast.Text(aliasNode, src)
			}
			imports[local] = importTarget{
				ResolvedFile: resolved,
				ExportName:   orig,
			}
		}

		// Collect default import (`import User from './user.model'`)
		for _, clause := range ast.FindDescendants(stmt, "import_clause") {
			for _, ch := range ast.NamedChildren(clause) {
				if ch.Type() == "identifier" {
					local := ast.Text(ch, src)
					imports[local] = importTarget{
						ResolvedFile: resolved,
						ExportName:   "default",
					}
				}
			}
		}
	}

	return imports
}

func resolveTSImportPath(baseDir, spec string) string {
	joined := filepath.Clean(filepath.Join(baseDir, spec))
	candidates := []string{
		joined,
		joined + ".ts",
		joined + ".tsx",
		filepath.Join(joined, "index.ts"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	return joined + ".ts"
}
