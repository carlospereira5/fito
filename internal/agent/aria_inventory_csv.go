package agent

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ProcessInventoryCSV lee un archivo CSV con formato (Codigo de barras,Nombre,Cantidad)
// y actualiza el stock en Loyverse de forma masiva y paralela.
func (a *Aria) ProcessInventoryCSV(ctx context.Context, path string) (string, error) {
	if a.loyverse == nil {
		return "", fmt.Errorf("loyverse client no configurado")
	}

	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("no pude abrir el CSV: %w", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	
	// Leer cabecera
	_, err = r.Read()
	if err != nil {
		return "", fmt.Errorf("error leyendo cabecera: %w", err)
	}

	// Mapear columnas (Codigo de barras,Nombre,Cantidad)
	// Asumimos el orden estricto visto en el archivo del usuario
	// 0: Barcode, 1: Name, 2: Quantity

	// 1. Obtener catálogo completo para mapear Barcode -> VariantID
	a.logger.Info("Descargando catálogo para mapeo de CSV...")
	items, err := a.loyverse.GetAllItems(ctx)
	if err != nil {
		return "", fmt.Errorf("error obteniendo catálogo: %w", err)
	}

	barcodeToVariantID := make(map[string]string)
	for _, item := range items {
		for _, v := range item.Variants {
			if sku := strings.TrimSpace(v.SKU); sku != "" {
				barcodeToVariantID[sku] = v.VariantID
			}
			if bc := strings.TrimSpace(v.Barcode); bc != "" {
				barcodeToVariantID[bc] = v.VariantID
			}
		}
	}

	updates := make(map[string]float64)
	var skipped int
	var line int = 1

	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			a.logger.Error("Error en línea del CSV", "line", line, "err", err)
			continue
		}

		if len(record) < 3 {
			skipped++
			continue
		}

		barcode := strings.TrimSpace(record[0])
		qtyStr := strings.TrimSpace(record[2])

		qty, err := strconv.ParseFloat(qtyStr, 64)
		if err != nil {
			a.logger.Warn("Cantidad inválida", "line", line, "barcode", barcode, "qty", qtyStr)
			skipped++
			continue
		}

		variantID, exists := barcodeToVariantID[barcode]
		if !exists {
			a.logger.Warn("Producto no encontrado por barcode", "line", line, "barcode", barcode)
			skipped++
			continue
		}

		updates[variantID] = qty
	}

	if len(updates) == 0 {
		return fmt.Sprintf("⚠️ No se encontraron productos válidos para actualizar. (Saltados: %d)", skipped), nil
	}

	a.logger.Info("Enviando actualizaciones a Loyverse...", "updates", len(updates))
	ok, failed, err := a.loyverse.UpdateStockBatch(ctx, updates)
	if err != nil {
		return "", fmt.Errorf("error en actualización batch: %w", err)
	}

	return fmt.Sprintf("✅ Procesado finalizado.\n- Actualizados: %d\n- Errores API: %d\n- No encontrados/inválidos: %d", ok, failed, skipped), nil
}
