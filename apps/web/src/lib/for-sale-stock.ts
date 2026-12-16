// Inventory-aware stock display for the public For Sale detail.
//
// Canonical authority is the backend `inventory_model` wire field
// ("unique" | "inventory"), served by GET /api/v1/for-sale/:id and projected
// into `ForSaleDetail.inventory_model`. Quantity (`quantity`) is the stock
// fact only — it must NEVER be used to infer the inventory mode
// (an `inventory` listing stays inventory even with 1 or 0 remaining,
// and a `unique` item always has quantity 1).
//
// Owner business rules:
//   - unique    -> no stock information anywhere (no attribute, no copy).
//   - inventory -> qty > 1: "Stok tersedia: N"; qty == 1: "Tersisa 1";
//                  qty <= 0: "Stok habis".
import type { ForSaleDetail } from '@/types/for-sale';

export type ForSaleStockInput = Pick<ForSaleDetail, 'inventory_model' | 'quantity'>;

export type StockAvailability =
  | { kind: 'out' }
  | { kind: 'last' }
  | { kind: 'available'; count: number };

function isInventory(sale: ForSaleStockInput): boolean {
  return sale.inventory_model === 'inventory';
}

/**
 * Value for the "Stok" row in the detail attribute list.
 * Returns null when no stock row may be rendered (unique, or unknown mode).
 */
export function stockAttributeValue(sale: ForSaleStockInput): string | null {
  if (!isInventory(sale)) return null;
  if (typeof sale.quantity !== 'number') return null;
  return `${sale.quantity}`;
}

/**
 * Availability copy for the price block.
 * Returns null when no stock copy may be rendered (unique, or unknown mode).
 */
export function stockAvailability(sale: ForSaleStockInput): StockAvailability | null {
  if (!isInventory(sale)) return null;
  if (typeof sale.quantity !== 'number') return null;
  if (sale.quantity <= 0) return { kind: 'out' };
  if (sale.quantity === 1) return { kind: 'last' };
  return { kind: 'available', count: sale.quantity };
}
