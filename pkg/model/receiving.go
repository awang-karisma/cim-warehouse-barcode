package model

// ReceivingStatus is the durable local workflow state for a warehouse receiving log.
type ReceivingStatus string

const (
	ReceivingDraft         ReceivingStatus = "draft"
	ReceivingReviewed      ReceivingStatus = "reviewed"
	ReceivingSubmitting    ReceivingStatus = "submitting"
	ReceivingSubmitted     ReceivingStatus = "submitted"
	ReceivingSubmitUnknown ReceivingStatus = "submit_unknown"
	ReceivingSubmitFailed  ReceivingStatus = "submit_failed"
)

// ReceivingLine is one independently counted inventory line in a receiving log.
type ReceivingLine struct {
	AccurateItemID int64    `json:"accurate_item_id"`
	ItemNo         string   `json:"item_no"`
	ItemName       string   `json:"item_name"`
	UnitName       string   `json:"unit_name"`
	ExpectedQty    *float64 `json:"expected_qty"`
	CartonCount    int64    `json:"carton_count"`
	PieceCount     int64    `json:"piece_count"`
	ReceivedQty    float64  `json:"received_qty"`
	LabelCopies    int64    `json:"label_copies"`
	Notes          string   `json:"notes"`
}

// ReceivingDraftInput contains the editable portion of a log.
type ReceivingDraftInput struct {
	VendorID       int64           `json:"vendor_id"`
	VendorNo       string          `json:"vendor_no"`
	SupplierName   string          `json:"supplier_name"`
	WarehouseID    int64           `json:"warehouse_id"`
	WarehouseName  string          `json:"warehouse_name"`
	TypeAutoNumber int64           `json:"type_auto_number"`
	SuratJalanNo   string          `json:"surat_jalan_no"`
	ReceiveDate    string          `json:"receive_date"`
	IsSample       bool            `json:"is_sample"`
	Notes          string          `json:"notes"`
	Lines          []ReceivingLine `json:"lines"`
}

// ReceivingLog is a local receiving record with immutable account snapshots and audit data.
type ReceivingLog struct {
	ID                    int64           `json:"id"`
	AccountID             int64           `json:"account_id"`
	DatabaseID            int64           `json:"database_id"`
	AccountName           string          `json:"account_name"`
	DatabaseAlias         string          `json:"database_alias"`
	VendorID              int64           `json:"vendor_id"`
	VendorNo              string          `json:"vendor_no"`
	SupplierName          string          `json:"supplier_name"`
	WarehouseID           int64           `json:"warehouse_id"`
	WarehouseName         string          `json:"warehouse_name"`
	TypeAutoNumber        int64           `json:"type_auto_number"`
	SuratJalanNo          string          `json:"surat_jalan_no"`
	ReceiveDate           string          `json:"receive_date"`
	IsSample              bool            `json:"is_sample"`
	Notes                 string          `json:"notes"`
	Status                ReceivingStatus `json:"status"`
	Revision              int64           `json:"revision"`
	UniqueDataNumber      int64           `json:"-"`
	SubmitStartedUnixMS   int64           `json:"-"`
	BGPID                 string          `json:"-"`
	AccurateReceiptID     int64           `json:"accurate_receipt_id"`
	AccurateReceiptNumber string          `json:"accurate_receipt_number"`
	SubmitError           string          `json:"submit_error"`
	CreatedBy             string          `json:"created_by"`
	ReviewedBy            string          `json:"reviewed_by"`
	SubmittedBy           string          `json:"submitted_by"`
	ReviewedAt            string          `json:"reviewed_at,omitempty"`
	SubmittedAt           string          `json:"submitted_at,omitempty"`
	CreatedAt             string          `json:"created_at"`
	UpdatedAt             string          `json:"updated_at"`
	Lines                 []ReceivingLine `json:"lines,omitempty"`
}
