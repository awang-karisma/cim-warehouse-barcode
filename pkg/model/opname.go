package model

import "github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"

// OpnameSessionStatus represents the local lifecycle state of a Stock Opname session.
type OpnameSessionStatus string

const (
	OpnameStatusActive    OpnameSessionStatus = "active"
	OpnameStatusCompleted OpnameSessionStatus = "completed"
)

// OpnameSubmitStatus represents the Accurate submission lifecycle for a Stock Opname session.
type OpnameSubmitStatus string

const (
	OpnameSubmitDraft      OpnameSubmitStatus = "draft"
	OpnameSubmitReviewed   OpnameSubmitStatus = "reviewed"
	OpnameSubmitSubmitting OpnameSubmitStatus = "submitting"
	OpnameSubmitSubmitted  OpnameSubmitStatus = "submitted"
	OpnameSubmitUnknown    OpnameSubmitStatus = "submit_unknown"
	OpnameSubmitFailed     OpnameSubmitStatus = "submit_failed"
)

// OpnameScanEvent is an immutable audit event emitted by each scan increment.
type OpnameScanEvent struct {
	ID              int64   `json:"id"`
	OpnameSessionID int64   `json:"opname_session_id"`
	OpnameLineID    int64   `json:"opname_line_id"`
	AccurateItemID  int64   `json:"accurate_item_id"`
	ItemNo          string  `json:"item_no"`
	UnitName        string  `json:"unit_name"`
	ScannedCode     string  `json:"scanned_code"`
	DeltaQty        float64 `json:"delta_qty"`
	Actor           string  `json:"actor"`
	CreatedAt       string  `json:"created_at"`
}
// OpnameLineSerial represents one serial or batch/lot entry on an opname line.
type OpnameLineSerial struct {
	ID           int64   `json:"id"`
	OpnameLineID int64   `json:"opname_line_id"`
	SerialNumber string  `json:"serial_number"`
	Quantity     float64 `json:"quantity"`
	ExpiredDate  string  `json:"expired_date,omitempty"`
	CreatedAt    string  `json:"created_at,omitempty"`
}

// OpnameLine represents one counted/expected item+unit row inside an opname session.
type OpnameLine struct {
	ID               int64                     `json:"id"`
	OpnameSessionID  int64                     `json:"opname_session_id"`
	LineOrder        int                       `json:"line_order"`
	OrderDetailID    int64                     `json:"order_detail_id"`
	AccurateItemID   int64                     `json:"accurate_item_id"`
	ItemNo           string                    `json:"item_no"`
	ItemName         string                    `json:"item_name"`
	UPCNo            string                    `json:"upc_no"`
	UnitID           int64                     `json:"unit_id"`
	UnitName         string                    `json:"unit_name"`
	UnitRatio        float64                   `json:"unit_ratio"`
	AvailableUnits   []accurate.ItemUnitOption `json:"available_units"`
	ManageSN         bool                      `json:"manage_sn"`
	ForceSN          bool                      `json:"force_sn"`
	ManageExpired    bool                      `json:"manage_expired"`
	SerialNumberType string                    `json:"serial_number_type"` // "UNIQUE", "BATCH", or ""
	BookQty          *float64                  `json:"book_qty"`           // nil when masked by Blind Mode
	CountedQty       float64                   `json:"counted_qty"`
	ExportedQty      float64                   `json:"exported_qty"`
	Variance         *float64                  `json:"variance"`           // counted_base - book_qty; nil when masked by Blind Mode
	StockFetchedAt   string                    `json:"stock_fetched_at,omitempty"`
	Notes            string                    `json:"notes"`
	Serials          []OpnameLineSerial        `json:"serials"`
	MetadataFetched  bool                      `json:"metadata_fetched"`
}

// OpnameExportBatch records an Excel export event for incremental batch tracking.
type OpnameExportBatch struct {
	ID              int64  `json:"id"`
	OpnameSessionID int64  `json:"opname_session_id"`
	Mode            string `json:"mode"` // "full" | "incremental"
	RowCount        int    `json:"row_count"`
	ExportedBy      string `json:"exported_by"`
	CreatedAt       string `json:"created_at"`
}

// OpnameSession is a persistent Stock Opname counting session with operator lease lock.
type OpnameSession struct {
	ID                int64               `json:"id"`
	AccountID         int64               `json:"account_id"`
	DatabaseID        int64               `json:"database_id"`
	AccountName       string              `json:"account_name"`
	DatabaseAlias     string              `json:"database_alias"`
	OpnameOrderID     int64               `json:"opname_order_id"`
	OpnameOrderNumber string              `json:"opname_order_number"`
	WarehouseID       int64               `json:"warehouse_id"`
	WarehouseName     string              `json:"warehouse_name"`
	BlindMode         bool                `json:"blind_mode"`
	CanViewBookStock  bool                `json:"can_view_book_stock"`
	TransDate         string              `json:"trans_date"`
	Notes             string              `json:"notes"`
	Status               OpnameSessionStatus `json:"status"`
	TypeAutoNumber       int64               `json:"type_auto_number"`
	SubmitStatus         OpnameSubmitStatus  `json:"submit_status"`
	UniqueDataNumber     int64               `json:"-"`
	SubmitStartedUnixMS  int64               `json:"-"`
	AccurateResultID     int64               `json:"accurate_result_id"`
	AccurateResultNumber string              `json:"accurate_result_number"`
	SubmitError          string              `json:"submit_error"`
	ReviewedBy           string              `json:"reviewed_by"`
	SubmittedBy          string              `json:"submitted_by"`
	ReviewedAt           string              `json:"reviewed_at,omitempty"`
	SubmittedAt          string              `json:"submitted_at,omitempty"`
	Revision             int64               `json:"revision"`
	LockedBy             string              `json:"locked_by"`
	LockToken            string              `json:"-"`
	IsLockOwner          bool                `json:"is_lock_owner"`
	LockedAt             string              `json:"locked_at,omitempty"`
	CreatedBy            string              `json:"created_by"`
	CreatedAt            string              `json:"created_at"`
	UpdatedAt            string              `json:"updated_at"`
	Lines                []OpnameLine        `json:"lines,omitempty"`
	ExportBatches        []OpnameExportBatch `json:"export_batches,omitempty"`
	ScanEvents           []OpnameScanEvent   `json:"scan_events,omitempty"`
}
// OpnameWarehouseScope restricts an Accurate account+database to specific permitted warehouses.
type OpnameWarehouseScope struct {
	AccountID     int64  `json:"account_id"`
	DatabaseID    int64  `json:"database_id"`
	WarehouseID   int64  `json:"warehouse_id"`
	WarehouseName string `json:"warehouse_name"`
}
