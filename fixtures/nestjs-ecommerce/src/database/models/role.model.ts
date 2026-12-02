import {
  AllowNull,
  AutoIncrement,
  BelongsToMany,
  Column,
  DataType,
  PrimaryKey,
  Table,
  Unique,
  Model,
} from 'sequelize-typescript';
import { User } from './user.model';
import { UserRole } from './user-role.model';

@Table({
  tableName: 'roles',
  timestamps: false,
})
export class Role extends Model<Role> {
  @PrimaryKey
  @AutoIncrement
  @Column(DataType.INTEGER)
  declare id: number;

  @AllowNull(false)
  @Unique
  @Column(DataType.STRING(64))
  declare name: string;

  @BelongsToMany(() => User, () => UserRole)
  declare users?: User[];
}
