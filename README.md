# NestERD (`nester`)

**NestERD** is a standalone Go CLI that automatically generates Entity Relationship Diagrams (**Mermaid `.mmd`**, **DBML `.dbml`**, and **JSON IR**) from existing **NestJS + Sequelize** projects — without requiring a NestJS runtime or modifying your source code.

## Features

- **Automatic Project Detection**: Detects NestJS (`@nestjs/core`), `package.json`, `tsconfig.json`, Sequelize, `sequelize-typescript`, Sequelize CLI (`.sequelizerc`), Umzug, migration directories, and model files (including feature-sliced NestJS modules).
- **TypeScript AST Entity Analysis**: Uses Tree-sitter (`go-tree-sitter`) to parse `@Table`, `@Column`, `@PrimaryKey`, `@AutoIncrement`, `@ForeignKey`, `@BelongsTo`, `@HasMany`, `@HasOne`, `@BelongsToMany`, `@Default`, `@AllowNull`, `@Unique`, `@Index`, composite primary keys, through tables, explicit FK names, and circular model references.
- **Chronological Migration Analysis**: Parses Sequelize CLI and Umzug `up` migrations (`createTable`, `dropTable`, `renameTable`, `addColumn`, `removeColumn`, `changeColumn`, `renameColumn`, `addConstraint`, `removeConstraint`, `addIndex`, `removeIndex`) and warns clearly on dynamic loops, helper functions, or raw SQL.
- **Inverse Relationship Deduplication**: Automatically merges inverse associations (e.g., `@HasMany` + `@BelongsTo`, `@HasOne` + `@BelongsTo`, `@BelongsToMany` pairs) into clean canonical edges.
- **Schema Reconciliation (`diff` / `validate`)**: Compares entity models against migrations to surface missing tables, missing columns, type mismatches, nullability drift, and FK mismatches.
- **Deterministic Outputs**: Generates clean Mermaid `erDiagram` (`.mmd`), DBML (`.dbml`), and JSON IR (`.json`).

---

## Installation

### Prerequisites

- **Go 1.23+**
- **C compiler (`gcc` / `clang`)** for compiling embedded Tree-sitter grammars via CGO

### Build from Source

```bash
go build -o nester .
```

Or install into `$GOPATH/bin`:

```bash
go install .
```

---

## Quick Start

```bash
# 1. Detect NestJS & Sequelize setup
nester detect --path ./my-nestjs-app

# 2. Optional: initialize .nesterdr.json
nester init --path ./my-nestjs-app

# 3. Analyze schema & warnings
nester analyze --path ./my-nestjs-app -v

# 4. Generate Mermaid and DBML ERDs
nester generate --path ./my-nestjs-app --source auto --format all --output ./docs/erd
```

### Example Output

```text
NestERD v0.1.0

✓ NestJS project detected
✓ Sequelize detected
✓ 3 migration files found
✓ 8 entity models found
✓ 8 tables discovered
✓ 8 relationships discovered

Schema analysis completed.

Generated:
  docs/erd/database.mmd
  docs/erd/database.dbml
  docs/erd/database.json
```

---

## CLI Commands

```bash
# Generate from migrations only (Mermaid)
nester generate --source migrations --format mermaid

# Generate from entities only (DBML)
nester generate --source entities --format dbml

# Auto-detect & reconcile both, generate all formats
nester generate --source auto --format all

# Watch for model/migration changes and regenerate automatically
nester generate --watch

# Compare entities vs migrations for drift (use --strict in CI)
nester diff --source entities --target migrations --strict

# Validate config, entities, migrations, and drift
nester validate --strict
```

---

## Configuration (`.nesterdr.json`)

NestERD works out of the box without configuration, or you can customize paths in `.nesterdr.json`:

```json
{
  "framework": "nestjs",
  "orm": "sequelize",
  "dialect": "postgres",
  "sources": {
    "migrations": "./src/database/migrations",
    "entities": "./src/database/models"
  },
  "output": {
    "directory": "./docs/erd",
    "formats": ["mermaid", "dbml"]
  },
  "exclude": ["node_modules", "dist", ".git", "coverage"]
}
```

---

## Testing

Run unit and integration tests (including the sample NestJS e-commerce project in `fixtures/nestjs-ecommerce`):

```bash
go test -v ./...
```

See [`docs/ARCHITECTURE.md`](./docs/ARCHITECTURE.md) for the full system architecture, IR data structures, design decisions, and multi-phase roadmap.
