package accurate

import (
	"context"
	"strings"
)

// Warehouse represents an Accurate Online inventory warehouse.
type Warehouse struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	DefaultWarehouse bool   `json:"defaultWarehouse"`
	ScrapWarehouse   bool   `json:"scrapWarehouse"`
	Suspended        bool   `json:"suspended"`
}

// ItemUnitOption represents one configured unit of measure for an inventory item.
type ItemUnitOption struct {
	UnitID   int64   `json:"unitId"`
	UnitName string  `json:"unitName"`
	Ratio    float64 `json:"ratio"`
}

// OpnameItemDetail holds warehouse-scoped stock, units, and SN/Batch flags for an item.
type OpnameItemDetail struct {
	ID               int64            `json:"id"`
	No               string           `json:"no"`
	Name             string           `json:"name"`
	UPCNo            string           `json:"upcNo"`
	WarehouseID      int64            `json:"warehouseId"`
	WarehouseName    string           `json:"warehouseName"`
	WarehouseStock   float64          `json:"warehouseStock"`
	Units            []ItemUnitOption `json:"units"`
	ManageSN         bool             `json:"manageSN"`
	ForceSN          bool             `json:"forceSN"`
	ManageExpired    bool             `json:"manageExpired"`
	SerialNumberType string           `json:"serialNumberType"` // "UNIQUE", "BATCH", or ""
}

// StockOpnameOrderLine is one expected item line inside a Perintah Stok Opname.
type StockOpnameOrderLine struct {
	OrderDetailID    int64            `json:"orderDetailId"`
	AccurateItemID   int64            `json:"accurateItemId"`
	ItemNo           string           `json:"itemNo"`
	ItemName         string           `json:"itemName"`
	UPCNo            string           `json:"upcNo"`
	UnitID           int64            `json:"unitId"`
	UnitName         string           `json:"unitName"`
	UnitRatio        float64          `json:"unitRatio"`
	BookQty          float64          `json:"bookQty"`
	QuantityResult   *float64         `json:"quantityResult,omitempty"`
	HasOpname        bool             `json:"hasOpname"`
	ManageSN         bool             `json:"manageSN"`
	ForceSN          bool             `json:"forceSN"`
	ManageExpired    bool             `json:"manageExpired"`
	SerialNumberType string           `json:"serialNumberType"`
	Units            []ItemUnitOption `json:"units,omitempty"`
}

// StockOpnameOrderDetail represents a Perintah Stok Opname header and expected lines.
type StockOpnameOrderDetail struct {
	ID            int64                  `json:"id"`
	Number        string                 `json:"number"`
	TransDate     string                 `json:"transDate"`
	Status        string                 `json:"status"`
	StatusName    string                 `json:"statusName"`
	WarehouseID   int64                  `json:"warehouseId"`
	WarehouseName string                 `json:"warehouseName"`
	Lines         []StockOpnameOrderLine `json:"lines"`
}

// ItemWarehouseSerial represents a serial/batch stock record for an item in a warehouse.
type ItemWarehouseSerial struct {
	Number         string  `json:"number"`
	RemainingStock float64 `json:"remainingStock"`
	ExpiredDate    string  `json:"expiredDate,omitempty"`
}

// OpnameProvider is the provider-agnostic capability interface implemented by both
// Web and Official Accurate providers so Stock Opname workflows never depend on provider internals.
type OpnameProvider interface {
	ListWarehouses(ctx context.Context, query string, page, pageSize int) ([]Warehouse, Pagination, error)
	GetStockOpnameOrderDetail(ctx context.Context, orderID int64) (StockOpnameOrderDetail, error)
	GetItemWarehouseDetail(ctx context.Context, itemID int64, warehouseID int64, warehouseName string) (OpnameItemDetail, error)
	ListItemMasterMetadata(ctx context.Context, query string, page, pageSize int) ([]OpnameItemDetail, Pagination, error)
	ListItemWarehouseSerials(ctx context.Context, itemID, warehouseID int64) ([]ItemWarehouseSerial, error)
}

// NormalizeSerialNumberType normalizes Accurate's serial number type strings
// ("UNIQUE", "UNIQUE_NUMBER", "BATCH", "BATCH_NUMBER") when ManageSN is enabled.
func NormalizeSerialNumberType(manageSN bool, raw string) string {
	if !manageSN {
		return ""
	}
	upper := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(upper, "BATCH"):
		return "BATCH"
	default:
		return "UNIQUE"
	}
}
