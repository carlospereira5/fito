package loyverse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"

	"github.com/shopspring/decimal"
)

// GetAllItems obtiene el catálogo completo manejando paginación.
func (c *Client) GetAllItems(ctx context.Context) ([]Item, error) {
	c.logger.Info("Fetching all items", "component", "loyverse")
	var all []Item
	cursor := ""
	for {
		params := url.Values{"limit": {"250"}}
		if cursor != "" {
			params.Set("cursor", cursor)
		}

		req, err := c.buildRequest(ctx, http.MethodGet, "/items", nil, params)
		if err != nil {
			return nil, err
		}

		var resp ItemsResponse
		if err := c.do(req, &resp); err != nil {
			return nil, err
		}

		all = append(all, resp.Items...)
		if resp.Cursor == "" {
			break
		}
		cursor = resp.Cursor
	}

	if len(all) == 0 {
		c.logger.Warn("GetAllItems returned empty catalog", "component", "loyverse")
	} else {
		c.logger.Info("Items fetched", "component", "loyverse", "count", len(all))
	}
	return all, nil
}

// UpdateItemCost actualiza el costo de un item y sus variantes.
// Estrategia simplificada pero segura: GET -> Modify Map -> POST.
func (c *Client) UpdateItemCost(ctx context.Context, itemID string, cost decimal.Decimal) error {
	c.logger.Info("Updating item cost", "component", "loyverse", "item_id", itemID, "cost", cost.String())

	req, err := c.buildRequest(ctx, http.MethodGet, "/items/"+itemID, nil, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.logger.Error("Network error fetching item for cost update", "component", "loyverse", "item_id", itemID, "err", err)
		return fmt.Errorf("loyverse: fetch item for cost update %s: %w", itemID, err)
	}
	defer resp.Body.Close()

	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		c.logger.Error("Failed to decode item response", "component", "loyverse", "item_id", itemID, "err", err)
		return fmt.Errorf("loyverse: decode item response %s: %w", itemID, err)
	}

	// Loyverse API espera floats en su JSON
	costFloat, _ := cost.Float64()

	// Actualizar costo
	item["track_stock"] = true
	item["cost"] = costFloat
	if variants, ok := item["variants"].([]any); ok {
		for _, v := range variants {
			if variant, ok := v.(map[string]any); ok {
				variant["cost"] = costFloat
				variant["purchase_cost"] = costFloat
			}
		}
	}

	body, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("loyverse: marshal item for cost update: %w", err)
	}
	postReq, err := c.buildRequest(ctx, http.MethodPost, "/items", bytes.NewReader(body), nil)
	if err != nil {
		return err
	}

	if err := c.do(postReq, nil); err != nil {
		return err
	}

	c.logger.Info("Item cost updated", "component", "loyverse", "item_id", itemID, "cost", cost.String())
	return nil
}

// resetWorkers controla la concurrencia contra la API de Loyverse.
// 5 workers = ~5x speedup sin riesgo de rate limiting.
const resetWorkers = 5

// ResetAllItemCosts pone el costo de TODOS los items a 0 en Loyverse.
// Usa un worker pool de resetWorkers goroutines para paralelizar los GET+POST por item.
// Retorna (exitosos, fallidos). Los errores por item se logean pero no abortan la operación.
func (c *Client) ResetAllItemCosts(ctx context.Context) (int, int, error) {
	items, err := c.GetAllItems(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("loyverse: reset costs: no se pudo obtener items: %w", err)
	}

	jobs := make(chan Item, len(items))
	for _, item := range items {
		jobs <- item
	}
	close(jobs)

	var okCount, failedCount int64
	zero := decimal.Zero

	var wg sync.WaitGroup
	for range resetWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				if updateErr := c.UpdateItemCost(ctx, item.ID, zero); updateErr != nil {
					c.logger.Error("No se pudo resetear costo", "item_id", item.ID, "name", item.ItemName, "err", updateErr)
					atomic.AddInt64(&failedCount, 1)
					continue
				}
				atomic.AddInt64(&okCount, 1)
			}
		}()
	}
	wg.Wait()

	return int(okCount), int(failedCount), nil
}
