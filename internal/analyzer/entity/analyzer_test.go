package entity

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nesterd/nester/internal/schema"
)

func TestAnalyzeFixtureEntities(t *testing.T) {
	root := filepath.Join("..", "..", "..", "fixtures", "nestjs-ecommerce")
	modelsDir := filepath.Join(root, "src", "database", "models")
	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		t.Fatalf("read models dir: %v", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(modelsDir, e.Name()))
		}
	}

	s, err := NewAnalyzer(root).Analyze("ecommerce", files)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if len(s.Tables) != 8 {
		t.Fatalf("expected 8 tables, got %d", len(s.Tables))
	}

	// Verify custom table name & index on Product -> catalog_products
	prod := s.FindTable("catalog_products")
	if prod == nil {
		t.Fatalf("expected catalog_products table")
	}
	if len(prod.Indexes) != 1 || prod.Indexes[0].Name != "idx_product_title" {
		t.Errorf("expected idx_product_title index on catalog_products, got %+v", prod.Indexes)
	}
	price := prod.FindColumn("price")
	if price == nil || price.Type != "decimal(10,2)" {
		t.Errorf("expected decimal(10,2) on catalog_products.price, got %+v", price)
	}

	// Verify composite PK on user_roles
	ur := s.FindTable("user_roles")
	if ur == nil || !ur.IsThrough {
		t.Fatalf("expected user_roles through table")
	}
	pks := ur.PrimaryKeyColumns()
	if len(pks) != 2 {
		t.Errorf("expected composite PK with 2 columns on user_roles, got %v", pks)
	}

	// Verify 1:1 relationship between users and profiles without duplicates
	var userProfileRels int
	for _, rel := range s.Relationships {
		if rel.FromTable == "users" && rel.ToTable == "profiles" {
			userProfileRels++
			if rel.Cardinality != schema.CardinalityOneToOne {
				t.Errorf("expected one-to-one cardinality between users and profiles, got %s", rel.Cardinality)
			}
		}
	}
	if userProfileRels != 1 {
		t.Errorf("expected exactly 1 relationship users->profiles, got %d", userProfileRels)
	}

	// Verify explicit FK name customer_id on orders
	orders := s.FindTable("orders")
	if orders == nil {
		t.Fatalf("expected orders table")
	}
	custCol := orders.FindColumn("customer_id")
	if custCol == nil || custCol.References == nil || custCol.References.Table != "users" {
		t.Errorf("expected customer_id FK referencing users, got %+v", custCol)
	}

	// Verify self-referential category relationship
	foundSelfRef := false
	for _, rel := range s.Relationships {
		if rel.FromTable == "categories" && rel.ToTable == "categories" && rel.ToColumn == "parent_id" {
			foundSelfRef = true
		}
	}
	if !foundSelfRef {
		t.Errorf("expected self-referential categories.parent_id relationship")
	}
}

func TestAnalyzeImplicitThroughAndDefaultID(t *testing.T) {
	tmp := t.TempDir()
	fileA := filepath.Join(tmp, "post.model.ts")
	fileB := filepath.Join(tmp, "tag.model.ts")

	postSrc := `
import { Table, Column, BelongsToMany, Model } from 'sequelize-typescript';
import { Tag } from './tag.model';

@Table({ tableName: 'posts', timestamps: false })
export class Post extends Model {
  @Column
  title!: string;

  @BelongsToMany(() => Tag, 'post_tags', 'post_id', 'tag_id')
  tags?: Tag[];
}
`
	tagSrc := `
import { Table, Column, BelongsToMany, Model } from 'sequelize-typescript';
import { Post } from './post.model';

@Table({ tableName: 'tags', timestamps: false })
export class Tag extends Model {
  @Column
  label!: string;

  @BelongsToMany(() => Post, 'post_tags', 'tag_id', 'post_id')
  posts?: Post[];
}
`
	if err := os.WriteFile(fileA, []byte(postSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte(tagSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := NewAnalyzer(tmp).Analyze("blog", []string{fileA, fileB})
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	posts := s.FindTable("posts")
	if posts == nil || posts.FindColumn("id") == nil || !posts.FindColumn("id").PrimaryKey {
		t.Errorf("expected implicit id PK on posts")
	}
	if len(s.Relationships) != 1 {
		t.Fatalf("expected 1 deduplicated many-to-many relationship, got %d (%+v)", len(s.Relationships), s.Relationships)
	}
	if s.Relationships[0].Cardinality != schema.CardinalityManyToMany {
		t.Errorf("expected many-to-many cardinality, got %s", s.Relationships[0].Cardinality)
	}
}
