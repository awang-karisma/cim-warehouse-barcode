package model

// ItemBarcode maps a supplier/carton/piece barcode alias to an Accurate item + unit multiplier.
type ItemBarcode struct {
	ID             int64   `json:"id"`
	AccountID      int64   `json:"account_id"`
	DatabaseID     int64   `json:"database_id"`
	Barcode        string  `json:"barcode"`
	AccurateItemID int64   `json:"accurate_item_id"`
	ItemNo         string  `json:"item_no"`
	ItemName       string  `json:"item_name"`
	UnitName       string  `json:"unit_name"`
	QtyPerScan     float64 `json:"qty_per_scan"`
	IsCarton       bool    `json:"is_carton"`
	Notes          string  `json:"notes"`
	CreatedBy      string  `json:"created_by"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}
