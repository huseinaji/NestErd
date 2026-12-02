# NestERD Architecture & Design Specification

## 1. System Architecture

NestERD is a standalone Go CLI that constructs Entity Relationship Diagrams (ERDs) from NestJS + Sequelize codebases without executing user code or requiring a NestJS runtime.

The system follows a strict 7-stage pipeline:

```
  [1. Source Discovery]   detector.Detect + filesystem.FindFiles
           │
           ▼
  [2. Source Parsing]     analyzer/entity (TS AST)  &  analyzer/migration (TS/JS AST)
           │                                        &  analyzer/database (Phase 3 SQL)
           ▼
  [3. Intermediate IR]    schema.Schema (Tables, Columns, Indexes, Constraints, Warnings)
           │
           ▼
  [4. Normalization]      schema.Normalize + NormalizeType (deterministic ordering & SQL types)
           │
           ▼
  [5. Relationship Res.]  relationship.Resolve (deduplicates inverse Sequelize associations)
           │
           ▼
  [6. Reconciliation]     reconciler.Reconcile (detects entity vs migration drift)
           │
           ▼
  [7. Output Generation]  generator/mermaid (.mmd), generator/dbml (.dbml), generator/json (.json)
```

### Separation of Concerns

1. **Source Discovery (`internal/detector`, `internal/filesystem`)**: Reads `package.json`, `tsconfig.json`, `.sequelizerc`, and `.nesterdr.json`; locates migration and model files deterministically using `--include`/`--exclude` filters.
2. **Source Parsing (`internal/analyzer/ast`, `internal/analyzer/entity`, `internal/analyzer/migration`)**: Parses TypeScript and JavaScript files into concrete syntax trees via Tree-sitter (`go-tree-sitter`). Entity and migration analyzers operate completely independently and never mutate target project files.
3. **Intermediate Schema Representation (`internal/schema`)**: ORM-agnostic IR decoupled from both Sequelize decorators and Mermaid/DBML output syntax.
4. **Schema Normalization (`internal/schema`)**: Canonicalizes Sequelize `DataType.*` and TypeScript types (`STRING(120)` -> `varchar(120)`, `DATE` -> `timestamp`, `DATEONLY` -> `date`) and enforces deterministic alphabetical sorting.
5. **Relationship Resolution (`internal/relationship`)**: Merges inverse Sequelize decorator pairs (`@HasMany` + `@BelongsTo`, `@HasOne` + `@BelongsTo`, `@BelongsToMany` + `@BelongsToMany`) and column-level foreign keys into unique canonical edges.
6. **Schema Reconciliation (`internal/reconciler`)**: Compares two IR snapshots (e.g., entities vs migrations) to flag missing tables, missing columns, type incompatibilities, nullability drift, and missing foreign keys.
7. **Output Generation (`internal/generator/*`)**: Pure `Generator` implementations transform the normalized IR into `.mmd`, `.dbml`, and `.json`.

---

## 2. Technical Design Decisions

1. **Tree-sitter AST over Regex or Node Subprocesses**
   - Regex breaks on nested decorator objects (`@Column({ type: DataTypes.DECIMAL(10, 2) })`), multi-line `queryInterface.createTable(...)` blocks, comments, and dynamic expressions.
   - Spawning `node` + `tsc` requires Node.js and project `node_modules` to be installed at runtime.
   - Embedding Tree-sitter (`go-tree-sitter` with TypeScript & JavaScript grammars) keeps NestERD a single fast native binary while giving full AST fidelity.
2. **Two-Pass Entity Resolution for Circular & Cross-File Imports**
   - Pass 1 parses every model file independently into a `parsedModel` AST summary with its local import map.
   - Pass 2 resolves `() => TargetModel` arrow functions across files, supporting circular imports (`User <-> Role`), barrel fallbacks, and self-referential models (`Category -> Category`).
3. **Honest Static Migration Boundaries**
   - Sequelize migrations are executable JS/TS, not declarative schemas.
   - Instead of pretending to evaluate arbitrary loops, helper functions, or raw SQL strings, `analyzer/migration` replays static `queryInterface.*` operations chronologically and emits structured `Warning` diagnostics (`MIGRATION_DYNAMIC_LOOP`, `MIGRATION_RAW_SQL`, `MIGRATION_DYNAMIC_HELPER`, `MIGRATION_SPREAD_COLUMNS`) recommending `--source database` or isolated temporary DB execution.
4. **Deterministic Output**
   - All discovered files, tables, indexes, constraints, relationships, and warnings are sorted deterministically before rendering so generated diagrams never produce noisy git diffs.
5. **Non-Invasive Read-Only Guarantees**
   - NestERD never writes to user source files or executes destructive database queries. Only `.nesterdr.json` (on `nester init`) and the configured ERD output directory (on `nester generate`) are written.

---

## 3. Directory Structure

```text
.
├── main.go                           # Binary entry point
├── go.mod / go.sum                   # Go module definition
├── cmd/                              # Cobra CLI commands
│   ├── root.go                       # Root command & global persistent flags
│   ├── init.go                       # `nester init`
│   ├── detect.go                     # `nester detect`
│   ├── analyze.go                    # `nester analyze`
│   ├── generate.go                   # `nester generate` (+ --watch loop)
│   ├── diff.go                       # `nester diff`
│   ├── validate.go                   # `nester validate`
│   └── cli_integration_test.go       # End-to-end fixture CLI test
├── internal/
│   ├── config/config.go              # .nesterdr.json loader & writer
│   ├── filesystem/filesystem.go      # Deterministic file walking & output writing
│   ├── logger/logger.go              # Structured CLI output & warnings formatter
│   ├── detector/                     # NestJS & Sequelize project auto-detection
│   ├── schema/                       # Intermediate Schema Representation (IR) & normalizer
│   ├── analyzer/
│   │   ├── ast/ts_ast.go             # Shared Tree-sitter TS/JS AST helpers
│   │   ├── entity/                   # sequelize-typescript decorator AST analyzer
│   │   ├── migration/                # Sequelize CLI / Umzug migration AST analyzer
│   │   └── database/                 # Phase 3 read-only SQL introspection boundary
│   ├── relationship/                 # Association normalization & deduplication
│   ├── reconciler/                   # Entity vs Migration drift engine
│   ├── pipeline/pipeline.go          # Orchestration pipeline
│   └── generator/
│       ├── generator.go              # Output Generator interface
│       ├── mermaid/                  # Mermaid erDiagram (.mmd) generator
│       ├── dbml/                     # DBML (.dbml) generator
│       └── json/                     # JSON IR (.json) generator
└── fixtures/nestjs-ecommerce/        # Sample NestJS Sequelize project & migrations
```

---

## 4. Intermediate Schema Data Structures

Defined in `internal/schema/schema.go`:

- `Schema`: `Name`, `Source`, `Dialect`, `Tables []*Table`, `Relationships []*Relationship`, `Warnings []Warning`
- `Table`: `Name`, `ModelName`, `SourceFile`, `Columns []*Column`, `Indexes []*Index`, `Constraints []*Constraint`, `IsThrough`, `Timestamps`, `Underscored`, `Paranoid`
- `Column`: `Name`, `PropertyName`, `Type`, `RawType`, `PrimaryKey`, `AutoIncrement`, `Nullable`, `Unique`, `UniqueGroup`, `DefaultValue`, `References *ForeignKeyRef`, `Comment`
- `ForeignKeyRef`: `Table`, `Column`, `OnDelete`, `OnUpdate`
- `Index`: `Name`, `Columns []string`, `Unique`, `Type`
- `Constraint`: `Name`, `Type`, `Columns []string`, `RefTable`, `RefColumns []string`, `OnDelete`, `OnUpdate`
- `Relationship`: `ID`, `FromTable`, `FromColumn`, `ToTable`, `ToColumn`, `Cardinality` (`one-to-one`, `one-to-many`, `many-to-many`), `Label`, `ThroughTable`, `OnDelete`, `OnUpdate`, `Optional`, `Source`
- `Warning`: `Code`, `Severity`, `File`, `Line`, `Message`, `Hint`

---

## 5. CLI Command Specification

Global flags: `--path/-p`, `--config`, `--verbose/-v`, `--include`, `--exclude`, `--version`.

| Command | Purpose | Key Flags |
|---|---|---|
| `nester init` | Generate `.nesterdr.json` using auto-detected paths | `--force` |
| `nester detect` | Report NestJS, Sequelize, migration, and entity detection | `--json` |
| `nester analyze` | Parse schemas, resolve relationships, and show warnings | `--source auto\|entities\|migrations\|database`, `--json` |
| `nester generate` | Write Mermaid, DBML, and/or JSON ERD artifacts | `--source`, `--format mermaid\|dbml\|json\|all`, `--output/-o`, `--watch/-w` |
| `nester diff` | Compare two schema sources for drift | `--source`, `--target`, `--strict`, `--json` |
| `nester validate` | Validate config, parse all sources, and check drift | `--strict` |

---

## 6. Dependency Selection with Justification

| Dependency | Role | Justification |
|---|---|---|
| `github.com/spf13/cobra` | CLI framework | De facto standard in Go CLI tooling (`kubectl`, `gh`, `hugo`); clean subcommands, persistent flags, shell completion, and help output. |
| `github.com/smacker/go-tree-sitter` | TypeScript & JavaScript AST parser | Embeds real `tree-sitter-typescript` and `tree-sitter-javascript` grammars in Go without requiring Node.js at runtime; tolerates partial syntax errors gracefully. |
| Go Standard Library (`encoding/json`, `os`, `path/filepath`, `testing`) | Config, JSON IR, filesystem, tests | Minimizes dependency footprint and keeps modules fast, auditable, and maintainable. |

---

## 7. Implementation Roadmap

- **Phase 1 (Implemented)**:
  - Project auto-detection (`package.json`, `tsconfig.json`, `.sequelizerc`, migrations, feature-sliced models)
  - TypeScript AST entity analyzer (`@Table`, `@Column`, `@PrimaryKey`, `@ForeignKey`, `@BelongsTo`, `@HasMany`, `@HasOne`, `@BelongsToMany`, `@Default`, `@AllowNull`, `@Unique`, `@Index`, composite PKs, through tables, circular imports)
  - AST migration analyzer (`createTable`, `dropTable`, `renameTable`, `addColumn`, `removeColumn`, `changeColumn`, `renameColumn`, `addConstraint`, `removeConstraint`, `addIndex`, `removeIndex`, plus dynamic pattern warnings)
  - Intermediate schema IR, relationship deduplication, schema reconciler (`diff`/`validate`), Mermaid & DBML & JSON generators, watch mode, unit & integration tests.
- **Phase 2 (Hardening & Extended Coverage)**:
  - Deepen `tsconfig.json` path-alias resolution (`@app/*`, `paths`) and barrel `index.ts` re-exports
  - Support Sequelize literal `sequelize.define(...)` / `Model.init(...)` models in addition to `sequelize-typescript` decorators
  - Expand `changeColumn` / `addConstraint` attribute-level diffing and migration squashing hints
- **Phase 3 (Live Introspection & Rich Rendering)**:
  - Read-only PostgreSQL (`pg_catalog` / `information_schema`), MySQL, and MariaDB database introspection via `internal/analyzer/database`
  - Native SVG rendering (headless graph layout or Graphviz/Mermaid integration)
  - Optional Bubble Tea interactive TUI schema explorer (`nester explore`)
