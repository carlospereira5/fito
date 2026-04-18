package loyverse

import (
	"time"

	"github.com/shopspring/decimal"
)

// ItemStore representa la asociación de un item a una tienda específica de Loyverse.
// Usada para obtener el StoreID cuando no hay registro de inventario (track_stock recién habilitado).
type ItemStore struct {
	StoreID string `json:"store_id"`
}

// Item representa un producto en Loyverse.
type Item struct {
	ID         string          `json:"id"`
	ItemName   string          `json:"item_name"`
	CategoryID string          `json:"category_id"`
	TrackStock bool            `json:"track_stock"`
	Cost       decimal.Decimal `json:"cost"`
	Variants   []Variant       `json:"variants"`
	Stores     []ItemStore     `json:"stores"`
}

// VariantStore representa el precio de una variante en una tienda específica.
// Es la fuente autoritativa de precio — siempre preferir sobre DefaultPrice.
type VariantStore struct {
	StoreID string          `json:"store_id"`
	Price   decimal.Decimal `json:"price"`
}

// Variant representa una variante de un producto.
type Variant struct {
	VariantID    string          `json:"variant_id"`
	ItemID       string          `json:"item_id"`
	SKU          string          `json:"sku"`
	Barcode      string          `json:"barcode"`
	Cost         decimal.Decimal `json:"cost"`
	PurchaseCost decimal.Decimal `json:"purchase_cost"`
	DefaultPrice decimal.Decimal `json:"default_price"`
	Stores       []VariantStore  `json:"stores"`
}

// Category representa una categoría de productos.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Receipt representa una boleta de venta o reembolso.
type Receipt struct {
	ReceiptNumber string `json:"receipt_number"`
	ReceiptType   string `json:"receipt_type"` // SALE, REFUND
	// Status puede ser DONE, CANCELLED u OPEN.
	// Loyverse asigna DONE a las transacciones completadas y CANCELLED a las anuladas.
	// Solo los receipts DONE deben contarse en reportes de ventas.
	Status     string          `json:"status"`
	TotalMoney decimal.Decimal `json:"total_money"`
	CreatedAt  time.Time       `json:"created_at"`
	// ReceiptDate es el timestamp real de la transacción en el POS.
	// Para ventas online coincide con CreatedAt. Para ventas offline (POS sin conexión),
	// CreatedAt = tiempo de upload al servidor; ReceiptDate = tiempo real de la venta.
	// Loyverse usa ReceiptDate (no CreatedAt) en sus reportes de Back Office.
	ReceiptDate time.Time  `json:"receipt_date"`
	LineItems   []LineItem `json:"line_items"`
}

// LineItem representa un producto vendido dentro de una boleta.
type LineItem struct {
	ItemID    string          `json:"item_id"`
	VariantID string          `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
}

// Shift representa un turno de caja.
type Shift struct {
	ID            string          `json:"id"`
	OpenedAt      time.Time       `json:"opened_at"`
	ClosedAt      time.Time       `json:"closed_at"`
	StartingCash  decimal.Decimal `json:"starting_cash"`
	CashPayments  decimal.Decimal `json:"cash_payments"`
	CashRefunds   decimal.Decimal `json:"cash_refunds"`
	PaidIn        decimal.Decimal `json:"paid_in"`
	PaidOut       decimal.Decimal `json:"paid_out"`
	ExpectedCash  decimal.Decimal `json:"expected_cash"`
	ActualCash    decimal.Decimal `json:"actual_cash"`
	GrossSales    decimal.Decimal `json:"gross_sales"`
	Refunds       decimal.Decimal `json:"refunds"`
	Discounts     decimal.Decimal `json:"discounts"`
	NetSales      decimal.Decimal `json:"net_sales"`
	Payments      []ShiftPayment  `json:"payments"`
	CashMovements []CashMovement  `json:"cash_movements"`
}

type ShiftPayment struct {
	PaymentTypeID string          `json:"payment_type_id"`
	MoneyAmount   decimal.Decimal `json:"money_amount"`
}

type CashMovement struct {
	Type        string          `json:"type"`
	MoneyAmount decimal.Decimal `json:"money_amount"`
	Comment     string          `json:"comment"`
	EmployeeID  string          `json:"employee_id"`
	CreatedAt   time.Time       `json:"created_at"`
}

// InventoryLevel representa el stock de una variante en una tienda.
type InventoryLevel struct {
	VariantID string          `json:"variant_id"`
	StoreID   string          `json:"store_id"`
	InStock   decimal.Decimal `json:"in_stock"`
}

// Response containers for pagination
type ItemsResponse struct {
	Items  []Item `json:"items"`
	Cursor string `json:"cursor"`
}

type ReceiptsResponse struct {
	Receipts []Receipt `json:"receipts"`
	Cursor   string    `json:"cursor"`
}

type ShiftsResponse struct {
	Shifts []Shift `json:"shifts"`
	Cursor string  `json:"cursor"`
}

type CategoriesResponse struct {
	Categories []Category `json:"categories"`
	Cursor     string     `json:"cursor"`
}

type InventoryResponse struct {
	Inventories []InventoryLevel `json:"inventory_levels"`
	Cursor      string           `json:"cursor"`
}
