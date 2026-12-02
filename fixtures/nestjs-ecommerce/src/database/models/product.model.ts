import {
  AllowNull,
  AutoIncrement,
  BelongsTo,
  Column,
  DataType,
  Default,
  ForeignKey,
  Index,
  PrimaryKey,
  Table,
  Unique,
  Model,
} from 'sequelize-typescript';
import { Category } from './category.model';

@Table({
  tableName: 'catalog_products',
  timestamps: true,
  underscored: true,
})
export class Product extends Model<Product> {
  @PrimaryKey
  @AutoIncrement
  @Column(DataType.INTEGER)
  declare id: number;

  @Unique
  @AllowNull(false)
  @Column(DataType.STRING(64))
  declare sku: string;

  @Index('idx_product_title')
  @AllowNull(false)
  @Column(DataType.STRING(200))
  declare title: string;

  @AllowNull(false)
  @Column(DataType.DECIMAL(10, 2))
  declare price: number;

  @Default(0)
  @AllowNull(false)
  @Column(DataType.INTEGER)
  declare stock: number;

  @ForeignKey(() => Category)
  @AllowNull(false)
  @Column({ type: DataType.INTEGER, field: 'category_id' })
  declare categoryId: number;

  @BelongsTo(() => Category)
  declare category?: Category;
}
