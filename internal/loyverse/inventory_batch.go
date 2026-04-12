package loyverse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/shopspring/decimal"
)

const stockResetWorkers = 5

// UpdateStockBatch actualiza el stock de múltiples variantes en paralelo.
// Recibe un mapa de variantID -> stock_after.
func (c *Client) UpdateStockBatch(ctx context.Context, updates map[string]float64) (ok int, failed int, err error) {
	if len(updates) == 0 {
		return 0, 0, nil
	}

	c.logger.Info("Iniciando actualización de stock en batch", "component", "loyverse", "cantidad", len(updates))

	type job struct {
		variantID string
		stock     float64
	}

	jobs := make(chan job, len(updates))
	for id, s := range updates {
		jobs <- job{variantID: id, stock: s}
	}
	close(jobs)

	// Necesitamos el StoreID para cada variante. Para simplificar y ser rápidos,
	// obtenemos todos los niveles de inventario actuales una sola vez.
	levels, err := c.GetInventoryLevels(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("error obteniendo niveles para batch: %w", err)
	}

	variantToStore := make(map[string]string)
	for _, l := range levels {
		variantToStore[l.VariantID] = l.StoreID
	}

	var okCount, failedCount int64
	var wg sync.WaitGroup

	for range stockResetWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				storeID, exists := variantToStore[j.variantID]
				if !exists {
					c.logger.Warn("Variante no encontrada en niveles de inventario, saltando", "variant_id", j.variantID)
					atomic.AddInt64(&failedCount, 1)
					continue
				}

				payload := map[string]any{
					"inventory_levels": []map[string]any{
						{
							"variant_id":  j.variantID,
							"store_id":    storeID,
							"stock_after": j.stock,
						},
					},
				}
				body, _ := json.Marshal(payload)
				req, _ := c.buildRequest(ctx, http.MethodPost, "/inventory", bytes.NewReader(body), nil)
				if doErr := c.do(req, nil); doErr != nil {
					c.logger.Error("Error actualizando stock en batch", "variant_id", j.variantID, "err", doErr)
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

// ResetNegativeStockLevels lleva a 0 todos los niveles de stock negativos en Loyverse.
// Calcula el complemento aditivo de cada item (delta = -InStock) para alcanzar el neutro 0.
// Eficiencia: 1 GET paginado para obtener todos los niveles + N POSTs en paralelo (sin re-fetch por item).
func (c *Client) ResetNegativeStockLevels(ctx context.Context) (ok int, failed int, err error) {
	levels, err := c.GetInventoryLevels(ctx)
	if err != nil {
		return 0, 0, err
	}

	// Filtrar solo niveles con stock negativo
	var negative []InventoryLevel
	for _, l := range levels {
		if l.InStock.LessThan(decimal.NewFromInt(0)) {
			negative = append(negative, l)
		}
	}

	if len(negative) == 0 {
		c.logger.Info("Sin niveles negativos", "component", "loyverse")
		return 0, 0, nil
	}

	c.logger.Info("Reseteando stock negativo a 0", "component", "loyverse", "cantidad", len(negative))

	jobs := make(chan InventoryLevel, len(negative))
	for _, l := range negative {
		jobs <- l
	}
	close(jobs)

	var okCount, failedCount int64
	var wg sync.WaitGroup

	for range stockResetWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for lvl := range jobs {
				// Complemento aditivo: stock_after = 0 = lvl.InStock + (-lvl.InStock)
				// Usamos los datos ya disponibles (VariantID + StoreID) — sin re-fetch.
				payload := map[string]any{
					"inventory_levels": []map[string]any{
						{
							"variant_id":  lvl.VariantID,
							"store_id":    lvl.StoreID,
							"stock_after": 0,
						},
					},
				}
				body, marshalErr := json.Marshal(payload)
				if marshalErr != nil {
					c.logger.Error("Error marshaling payload de reset stock", "variant_id", lvl.VariantID, "err", marshalErr)
					atomic.AddInt64(&failedCount, 1)
					continue
				}
				req, buildErr := c.buildRequest(ctx, http.MethodPost, "/inventory", bytes.NewReader(body), nil)
				if buildErr != nil {
					c.logger.Error("Error construyendo request de reset stock", "variant_id", lvl.VariantID, "err", buildErr)
					atomic.AddInt64(&failedCount, 1)
					continue
				}
				if doErr := c.do(req, nil); doErr != nil {
					c.logger.Error("Error reseteando stock negativo", "variant_id", lvl.VariantID, "stock_antes", lvl.InStock, "err", doErr)
					atomic.AddInt64(&failedCount, 1)
					continue
				}
				c.logger.Info("Stock negativo corregido", "component", "loyverse", "variant_id", lvl.VariantID, "stock_antes", lvl.InStock)
				atomic.AddInt64(&okCount, 1)
			}
		}()
	}
	wg.Wait()

	return int(okCount), int(failedCount), nil
}
