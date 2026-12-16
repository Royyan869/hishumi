import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;

/// Order Item - individual item dalam order.
///
/// HISTORICAL SNAPSHOT: [name], [variety], [sizeCm] and [inventoryModel] are
/// frozen at order creation. They are never re-read from the live
/// listing/Product, so a sold/withdrawn/relisted item still renders what the
/// buyer purchased.
class OrderItem extends Equatable {
  final String id;
  final String productId;
  final String name;
  final double price;
  final int quantity;
  final String? variety;
  final double? sizeCm;

  /// Transaction model snapshot at order creation. Auction always snapshots
  /// [ForSaleInventoryModel.unique]; ForSale preserves the seller's model.
  final ForSaleInventoryModel? inventoryModel;

  const OrderItem({
    required this.id,
    required this.productId,
    required this.name,
    required this.price,
    required this.quantity,
    this.variety,
    this.sizeCm,
    this.inventoryModel,
  });

  @override
  List<Object?> get props => [
    id,
    productId,
    name,
    price,
    quantity,
    variety,
    sizeCm,
    inventoryModel,
  ];
}
