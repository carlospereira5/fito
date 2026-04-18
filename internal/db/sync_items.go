package db

import (
	"context"
	"fmt"

	"fito/internal/loyverse"
)

func (s *SQLite) UpsertItems(ctx context.Context, items []loyverse.Item) error {
	if len(items) == 0 {
		return nil
	}

	query := `INSERT INTO items (id, name, category_id, cost_int, price_int, stock_int)
	      VALUES (?, ?, ?, ?, ?, 0)
	      ON CONFLICT(id) DO UPDATE SET
	      name = excluded.name,
	      category_id = excluded.category_id,
	      cost_int = excluded.cost_int,
	      price_int = excluded.price_int`
	for _, item := range items {
		costInt := toCents(item.Cost)
		priceInt := int64(0)
		if len(item.Variants) > 0 {
			v := item.Variants[0]
			if len(v.Stores) > 0 && v.Stores[0].Price.IsPositive() {
				priceInt = toCents(v.Stores[0].Price)
			} else if v.DefaultPrice.IsPositive() {
				priceInt = toCents(v.DefaultPrice)
			}
		}
		if _, err := s.Db.ExecContext(ctx, query, item.ID, item.ItemName, item.CategoryID, costInt, priceInt); err != nil {
			s.Logger.Error("Error en upsert de ítem", "item_id", item.ID, "err", err)
			return fmt.Errorf("db: upsert item %s: %w", item.ID, err)
		}
	}
	return nil
}

// UpsertStockLevels actualiza el stock de cada ítem a partir de los niveles de inventario.
// Requiere los items para construir internamente el mapa variantID → itemID.
func (s *SQLite) UpsertStockLevels(ctx context.Context, items []loyverse.Item, levels []loyverse.InventoryLevel) error {
	if len(levels) == 0 {
		return nil
	}
	varToItem := make(map[string]string, len(items))
	for _, it := range items {
		for _, v := range it.Variants {
			varToItem[v.VariantID] = it.ID
		}
	}

	query := `UPDATE items SET stock_int = ? WHERE id = ?`
	for _, lvl := range levels {
		itemID, ok := varToItem[lvl.VariantID]
		if !ok {
			continue
		}
		if _, err := s.Db.ExecContext(ctx, query, toCents(lvl.InStock), itemID); err != nil {
			return fmt.Errorf("db: update stock item %s: %w", itemID, err)
		}
	}
	// Items sin tracking en Loyverse pueden quedar con stock negativo del estado anterior.
	if _, err := s.Db.ExecContext(ctx, "UPDATE items SET stock_int = 0 WHERE stock_int < 0"); err != nil {
		return fmt.Errorf("db: reset negative stock: %w", err)
	}
	return nil
}
