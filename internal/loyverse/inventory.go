package loyverse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/shopspring/decimal"
)

// GetInventoryLevels obtiene los niveles de stock para todas las variantes.
func (c *Client) GetInventoryLevels(ctx context.Context) ([]InventoryLevel, error) {
	c.logger.Info("Fetching all inventory levels", "component", "loyverse")
	var all []InventoryLevel
	cursor := ""
	for {
		params := url.Values{"limit": {"250"}}
		if cursor != "" {
			params.Set("cursor", cursor)
		}

		req, err := c.buildRequest(ctx, http.MethodGet, "/inventory", nil, params)
		if err != nil {
			return nil, err
		}

		var resp InventoryResponse
		if err := c.do(req, &resp); err != nil {
			return nil, err
		}

		all = append(all, resp.Inventories...)
		if resp.Cursor == "" {
			break
		}
		cursor = resp.Cursor
	}

	c.logger.Info("Inventory levels fetched", "component", "loyverse", "count", len(all))
	return all, nil
}

// GetItemStock consulta en tiempo real el stock actual de un producto en Loyverse.
func (c *Client) GetItemStock(ctx context.Context, itemID string) (decimal.Decimal, error) {
	c.logger.Info("Querying item stock", "component", "loyverse", "item_id", itemID)

	// 1. Obtener la variante principal
	reqItem, err := c.buildRequest(ctx, http.MethodGet, "/items/"+itemID, nil, nil)
	if err != nil {
		return decimal.NewFromInt(0), err
	}

	var item Item
	if err := c.do(reqItem, &item); err != nil {
		return decimal.NewFromInt(0), fmt.Errorf("loyverse: get item %s: %w", itemID, err)
	}

	if len(item.Variants) == 0 {
		c.logger.Warn("Item has no variants", "component", "loyverse", "item_id", itemID)
		return decimal.NewFromInt(0), fmt.Errorf("loyverse: item %s has no variants", itemID)
	}
	variantID := item.Variants[0].VariantID

	// 2. Consultar el inventario específico
	params := url.Values{"variant_ids": {variantID}}
	reqInv, err := c.buildRequest(ctx, http.MethodGet, "/inventory", nil, params)
	if err != nil {
		return decimal.NewFromInt(0), err
	}

	var invResp InventoryResponse
	if err := c.do(reqInv, &invResp); err != nil {
		return decimal.NewFromInt(0), fmt.Errorf("loyverse: get inventory for variant %s: %w", variantID, err)
	}

	if len(invResp.Inventories) == 0 {
		c.logger.Warn("No inventory record for variant, assuming zero stock", "component", "loyverse", "item_id", itemID, "variant_id", variantID)
		return decimal.NewFromInt(0), nil // Si no hay registro, asumimos stock 0
	}

	stock := invResp.Inventories[0].InStock
	c.logger.Info("Item stock retrieved", "component", "loyverse", "item_id", itemID, "in_stock", stock)
	return stock, nil
}

// AddStock incrementa el stock de un producto buscando su variante principal y tienda.
func (c *Client) AddStock(ctx context.Context, itemID string, quantity float64) error {
	return c.adjustStock(ctx, itemID, quantity)
}

// DeductStock reduce el stock de un producto buscando su variante principal y tienda.
func (c *Client) DeductStock(ctx context.Context, itemID string, quantity float64) error {
	return c.adjustStock(ctx, itemID, -quantity)
}

// adjustStock es un helper interno para sumar o restar stock usando la API absoluta de Loyverse.
func (c *Client) adjustStock(ctx context.Context, itemID string, delta float64) error {
	c.logger.Info("Adjusting stock", "component", "loyverse", "item_id", itemID, "delta", delta)

	// 1. Obtener el item para sacar su VariantID principal
	reqItem, err := c.buildRequest(ctx, http.MethodGet, "/items/"+itemID, nil, nil)
	if err != nil {
		return err
	}

	var item Item
	if err := c.do(reqItem, &item); err != nil {
		return fmt.Errorf("loyverse: get item %s: %w", itemID, err)
	}

	if len(item.Variants) == 0 {
		c.logger.Warn("Cannot adjust stock: item has no variants", "component", "loyverse", "item_id", itemID)
		return fmt.Errorf("loyverse: item %s has no variants", itemID)
	}
	variantID := item.Variants[0].VariantID

	// 2. Obtener el inventario actual de esa variante para conocer la tienda y el stock actual
	params := url.Values{"variant_ids": {variantID}}
	reqInv, err := c.buildRequest(ctx, http.MethodGet, "/inventory", nil, params)
	if err != nil {
		return err
	}

	var invResp InventoryResponse
	if err := c.do(reqInv, &invResp); err != nil {
		return fmt.Errorf("loyverse: get inventory for variant %s: %w", variantID, err)
	}

	// 3. Determinar storeID y stock actual.
	// Si no hay registro de inventario (ej: track_stock recién habilitado), usamos la primera
	// tienda del item para crear el registro inicial con stock base = 0.
	var storeID string
	var currentStock decimal.Decimal

	if len(invResp.Inventories) == 0 {
		if len(item.Stores) == 0 {
			c.logger.Error("Sin registro de inventario ni tiendas para el item", "component", "loyverse", "item_id", itemID, "variant_id", variantID)
			return fmt.Errorf("loyverse: no hay inventory ni stores para item %s", itemID)
		}
		storeID = item.Stores[0].StoreID
		currentStock = decimal.NewFromInt(0)
		c.logger.Warn("Sin registro de inventario, creando inicial con stock base 0",
			"component", "loyverse", "item_id", itemID, "store_id", storeID)
	} else {
		storeID = invResp.Inventories[0].StoreID
		currentStock = invResp.Inventories[0].InStock
	}

	newStock := currentStock.Add(decimal.NewFromFloat(delta))
	c.logger.Info("Stock adjustment calculated", "component", "loyverse", "item_id", itemID, "stock_before", currentStock, "delta", delta, "stock_after", newStock)

	payload := map[string]any{
		"inventory_levels": []map[string]any{
			{
				"variant_id":  variantID,
				"store_id":    storeID,
				"stock_after": newStock,
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	postReq, err := c.buildRequest(ctx, http.MethodPost, "/inventory", bytes.NewReader(body), nil)
	if err != nil {
		return err
	}

	if err := c.do(postReq, nil); err != nil {
		return fmt.Errorf("loyverse: update inventory: %w", err)
	}

	c.logger.Info("Stock adjusted successfully", "component", "loyverse", "item_id", itemID, "stock_after", newStock)
	return nil
}
