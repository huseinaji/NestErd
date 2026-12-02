import {
  AllowNull,
  AutoIncrement,
  BelongsTo,
  Column,
  DataType,
  ForeignKey,
  HasMany,
  PrimaryKey,
  Table,
  Model,
} from 'sequelize-typescript';
import { Product } from './product.model';

@Table({
  tableName: 'categories',
  timestamps: true,
  underscored: true,
})
export class Category extends Model<Category> {
  @PrimaryKey
  @AutoIncrement
  @Column(DataType.INTEGER)
  declare id: number;

  @AllowNull(false)
  @Column(DataType.STRING(100))
  declare name: string;

  @ForeignKey(() => Category)
  @AllowNull(true)
  @Column({ type: DataType.INTEGER, field: 'parent_id' })
  declare parentId?: number | null;

  @BelongsTo(() => Category, { foreignKey: 'parent_id' })
  declare parent?: Category;

  @HasMany(() => Category, { foreignKey: 'parent_id' })
  declare children?: Category[];

  @HasMany(() => Product)
  declare products?: Product[];
}
