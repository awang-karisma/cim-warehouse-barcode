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

// OpnameResultAutoNumber is an Accurate Hasil Stok Opname (OPR) auto-numbering sequence.
type OpnameResultAutoNumber struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// OpnameResultSerial represents one serial or batch entry submitted on a Stock Opname Result line.
type OpnameResultSerial struct {
	SerialNumber string  `json:"serialNumber"`
	Quantity     float64 `json:"quantity"`
	ExpiredDate  string  `json:"expiredDate,omitempty"`
}

// OpnameResultSaveLine represents one counted item+unit line sent to Accurate Stock Opname Result.
type OpnameResultSaveLine struct {
	AccurateItemID   int64                `json:"accurateItemId"`
	ItemNo           string               `json:"itemNo"`
	ItemUnitID       int64                `json:"itemUnitId"`
	UnitName         string               `json:"unitName"`
	UnitRatio        float64              `json:"unitRatio"`
	Quantity         float64              `json:"quantity"`
	ManageSN         bool                 `json:"manageSN"`
	SerialNumberType string               `json:"serialNumberType"`
	Serials          []OpnameResultSerial `json:"serials,omitempty"`
}

// OpnameResultSaveInput contains the provider-agnostic Stock Opname Result submission payload.
type OpnameResultSaveInput struct {
	UniqueDataNumber  int64                  `json:"uniqueDataNumber"`
	TypeAutoNumber    int64                  `json:"typeAutoNumber"`
	OpnameOrderID     int64                  `json:"opnameOrderId"`
	OpnameOrderNumber string                 `json:"opnameOrderNumber"`
	TransDate         string                 `json:"transDate"` // DD/MM/YYYY
	Description       string                 `json:"description"`
	IgnoreWarning     bool                   `json:"ignoreWarning"`
	Lines             []OpnameResultSaveLine `json:"lines"`
}

// OpnameResultSaveState classifies the outcome of saving a Stock Opname Result.
type OpnameResultSaveState string

const (
	OpnameResultSaved    OpnameResultSaveState = "saved"
	OpnameResultRejected OpnameResultSaveState = "rejected"
	OpnameResultUnknown  OpnameResultSaveState = "unknown"
)

// OpnameResultSaveOutput holds the normalized result of SaveStockOpnameResult.
type OpnameResultSaveOutput struct {
	State       OpnameResultSaveState `json:"state"`
	ID          int64                 `json:"id"`
	Number      string                `json:"number"`
	HasWarnings bool                  `json:"hasWarnings,omitempty"`
	Messages    []string              `json:"messages,omitempty"`
}

// OpnameResultIdentity represents a reconciled Stock Opname Result found in Accurate.
type OpnameResultIdentity struct {
	ID          int64  `json:"id"`
	Number      string `json:"number"`
	Description string `json:"description"`
}

// OpnameSubmitProvider adds direct Stock Opname Result submission and reconciliation capabilities.
type OpnameSubmitProvider interface {
	ListStockOpnameResultNumbering(ctx context.Context) ([]OpnameResultAutoNumber, error)
	SaveStockOpnameResult(ctx context.Context, input OpnameResultSaveInput) (OpnameResultSaveOutput, error)
	FindStockOpnameResultByMarker(ctx context.Context, marker string) (*OpnameResultIdentity, error)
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
