import {
  AllowNull,
  Column,
  DataType,
  Default,
  ForeignKey,
  PrimaryKey,
  Table,
  Model,
} from 'sequelize-typescript';
import { User } from './user.model';
import { Role } from './role.model';

@Table({
  tableName: 'user_roles',
  timestamps: false,
  underscored: true,
})
export class UserRole extends Model<UserRole> {
  @PrimaryKey
  @ForeignKey(() => User)
  @AllowNull(false)
  @Column({ type: DataType.INTEGER, field: 'user_id' })
  declare userId: number;

  @PrimaryKey
  @ForeignKey(() => Role)
  @AllowNull(false)
  @Column({ type: DataType.INTEGER, field: 'role_id' })
  declare roleId: number;

  @Default(DataType.NOW)
  @AllowNull(false)
  @Column({ type: DataType.DATE, field: 'assigned_at' })
  declare assignedAt: Date;
}
