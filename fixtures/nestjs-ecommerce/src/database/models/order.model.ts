import {
  AllowNull,
  BelongsTo,
  Column,
  DataType,
  Default,
  ForeignKey,
  HasMany,
  PrimaryKey,
  Table,
  Model,
} from 'sequelize-typescript';
import { User } from './user.model';
import { OrderItem } from './order-item.model';

@Table({
  tableName: 'orders',
  timestamps: true,
  underscored: true,
})
export class Order extends Model<Order> {
  @PrimaryKey
  @Default(DataType.UUIDV4)
  @Column(DataType.UUID)
  declare id: string;

  @ForeignKey(() => User)
  @AllowNull(false)
  @Column({ type: DataType.INTEGER, field: 'customer_id' })
  declare customerId: number;

  @Default('pending')
  @AllowNull(false)
  @Column(DataType.ENUM('pending', 'paid', 'shipped', 'cancelled'))
  declare status: string;

  @AllowNull(false)
  @Column({ type: DataType.DECIMAL(12, 2), field: 'total_amount' })
  declare totalAmount: number;

  @BelongsTo(() => User, { foreignKey: 'customer_id' })
  declare customer?: User;

  @HasMany(() => OrderItem)
  declare items?: OrderItem[];
}
