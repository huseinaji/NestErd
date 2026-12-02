import {
  AllowNull,
  BelongsTo,
  Column,
  DataType,
  ForeignKey,
  PrimaryKey,
  Table,
  Model,
} from 'sequelize-typescript';
import { Order } from './order.model';
import { Product } from './product.model';

@Table({
  tableName: 'order_items',
  timestamps: false,
  underscored: true,
})
export class OrderItem extends Model<OrderItem> {
  @PrimaryKey
  @ForeignKey(() => Order)
  @AllowNull(false)
  @Column({ type: DataType.UUID, field: 'order_id' })
  declare orderId: string;

  @PrimaryKey
  @ForeignKey(() => Product)
  @AllowNull(false)
  @Column({ type: DataType.INTEGER, field: 'product_id' })
  declare productId: number;

  @AllowNull(false)
  @Column(DataType.INTEGER)
  declare quantity: number;

  @AllowNull(false)
  @Column({ type: DataType.DECIMAL(10, 2), field: 'unit_price' })
  declare unitPrice: number;

  @BelongsTo(() => Order)
  declare order?: Order;

  @BelongsTo(() => Product)
  declare product?: Product;
}
