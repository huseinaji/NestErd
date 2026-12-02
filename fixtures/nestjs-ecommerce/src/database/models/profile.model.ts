import {
  AllowNull,
  AutoIncrement,
  BelongsTo,
  Column,
  DataType,
  ForeignKey,
  PrimaryKey,
  Table,
  Unique,
  Model,
} from 'sequelize-typescript';
import { User } from './user.model';

@Table({
  tableName: 'profiles',
  timestamps: true,
  underscored: true,
})
export class Profile extends Model<Profile> {
  @PrimaryKey
  @AutoIncrement
  @Column(DataType.INTEGER)
  declare id: number;

  @ForeignKey(() => User)
  @AllowNull(false)
  @Unique
  @Column({ type: DataType.INTEGER, field: 'user_id' })
  declare userId: number;

  @Column(DataType.TEXT)
  declare bio?: string;

  @Column({ type: DataType.STRING(255), field: 'avatar_url' })
  declare avatarUrl?: string;

  @BelongsTo(() => User)
  declare user?: User;
}
