import {
  AllowNull,
  AutoIncrement,
  BelongsToMany,
  Column,
  DataType,
  Default,
  HasMany,
  HasOne,
  PrimaryKey,
  Table,
  Unique,
  Model,
} from 'sequelize-typescript';
import { Profile } from './profile.model';
import { Role } from './role.model';
import { UserRole } from './user-role.model';
import { Order } from './order.model';

@Table({
  tableName: 'users',
  timestamps: true,
  underscored: true,
})
export class User extends Model<User> {
  @PrimaryKey
  @AutoIncrement
  @Column(DataType.INTEGER)
  declare id: number;

  @AllowNull(false)
  @Unique
  @Column(DataType.STRING(255))
  declare email: string;

  @AllowNull(false)
  @Column({ type: DataType.STRING(120), field: 'full_name' })
  declare fullName: string;

  @Default(true)
  @AllowNull(false)
  @Column(DataType.BOOLEAN)
  declare isActive: boolean;

  @HasOne(() => Profile)
  declare profile?: Profile;

  @HasMany(() => Order, { foreignKey: 'customer_id' })
  declare orders?: Order[];

  @BelongsToMany(() => Role, () => UserRole)
  declare roles?: Role[];
}
