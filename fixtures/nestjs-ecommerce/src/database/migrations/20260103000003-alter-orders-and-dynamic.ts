import { QueryInterface, DataTypes } from 'sequelize';

export async function up(queryInterface: QueryInterface): Promise<void> {
  await queryInterface.renameColumn('orders', 'user_ref_id', 'customer_id');

  await queryInterface.addConstraint('orders', {
    fields: ['customer_id'],
    type: 'foreign key',
    name: 'fk_orders_customer_id',
    references: {
      table: 'users',
      field: 'id',
    },
    onDelete: 'RESTRICT',
    onUpdate: 'CASCADE',
  });

  await queryInterface.addColumn('orders', 'tracking_code', {
    type: DataTypes.STRING(100),
    allowNull: true,
  });

  // Intentional dynamic SQL to validate NestERD dynamic migration warning detection.
  await queryInterface.sequelize.query('CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);');
}

export async function down(queryInterface: QueryInterface): Promise<void> {
  await queryInterface.removeColumn('orders', 'tracking_code');
  await queryInterface.removeConstraint('orders', 'fk_orders_customer_id');
  await queryInterface.renameColumn('orders', 'customer_id', 'user_ref_id');
}
