package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
)

// CreateItemBarcodeInput holds fields to create or update a local barcode alias.
type CreateItemBarcodeInput struct {
	AccountID      int64
	DatabaseID     int64
	Barcode        string
	AccurateItemID int64
	ItemNo         string
	ItemName       string
	UnitName       string
	QtyPerScan     float64
	IsCarton       bool
	Notes          string
	CreatedBy      string
}

// UpsertItemBarcode creates or updates a barcode alias scoped to (account_id, database_id, barcode).
func (s *Storage) UpsertItemBarcode(ctx context.Context, in CreateItemBarcodeInput) (model.ItemBarcode, error) {
	barcode := strings.TrimSpace(in.Barcode)
	if barcode == "" || in.AccountID <= 0 || in.DatabaseID <= 0 || in.AccurateItemID <= 0 {
		return model.ItemBarcode{}, errors.New("account_id, database_id, barcode, and accurate_item_id are required")
	}
	qty := in.QtyPerScan
	if qty <= 0 {
		qty = 1
	}

	var id int64
	err := s.db.QueryRowContext(ctx, s.rebind(`
		INSERT INTO item_barcodes (
			account_id, database_id, barcode, accurate_item_id, item_no, item_name,
			unit_name, qty_per_scan, is_carton, notes, created_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (account_id, database_id, barcode) DO UPDATE SET
			accurate_item_id = excluded.accurate_item_id,
			item_no = excluded.item_no,
			item_name = excluded.item_name,
			unit_name = excluded.unit_name,
			qty_per_scan = excluded.qty_per_scan,
			is_carton = excluded.is_carton,
			notes = excluded.notes,
			updated_at = CURRENT_TIMESTAMP
		RETURNING id
	`),
		in.AccountID, in.DatabaseID, barcode, in.AccurateItemID,
		strings.TrimSpace(in.ItemNo), strings.TrimSpace(in.ItemName),
		strings.TrimSpace(in.UnitName), qty, boolToInt(in.IsCarton),
		strings.TrimSpace(in.Notes), strings.TrimSpace(in.CreatedBy),
	).Scan(&id)
	if err != nil {
		return model.ItemBarcode{}, err
	}
	return s.GetItemBarcodeByID(ctx, id)
}

// GetItemBarcodeByID returns a single barcode alias by primary key.
func (s *Storage) GetItemBarcodeByID(ctx context.Context, id int64) (model.ItemBarcode, error) {
	var out model.ItemBarcode
	var isCarton int
	var createdAt, updatedAt timestampString
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, account_id, database_id, barcode, accurate_item_id, item_no, item_name,
		       unit_name, qty_per_scan, is_carton, notes, created_by, created_at, updated_at
		FROM item_barcodes WHERE id = ?
	`), id).Scan(
		&out.ID, &out.AccountID, &out.DatabaseID, &out.Barcode, &out.AccurateItemID,
		&out.ItemNo, &out.ItemName, &out.UnitName, &out.QtyPerScan, &isCarton,
		&out.Notes, &out.CreatedBy, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ItemBarcode{}, ErrNotFound
		}
		return model.ItemBarcode{}, err
	}
	out.IsCarton = isCarton != 0
	out.CreatedAt = createdAt.value
	out.UpdatedAt = updatedAt.value
	return out, nil
}

// FindItemBarcode looks up an exact barcode alias for a given account + database.
func (s *Storage) FindItemBarcode(ctx context.Context, accountID, databaseID int64, barcode string) (model.ItemBarcode, error) {
	code := strings.TrimSpace(barcode)
	if code == "" || accountID <= 0 || databaseID <= 0 {
		return model.ItemBarcode{}, ErrNotFound
	}
	var out model.ItemBarcode
	var isCarton int
	var createdAt, updatedAt timestampString
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, account_id, database_id, barcode, accurate_item_id, item_no, item_name,
		       unit_name, qty_per_scan, is_carton, notes, created_by, created_at, updated_at
		FROM item_barcodes
		WHERE account_id = ? AND database_id = ? AND LOWER(barcode) = LOWER(?)
		LIMIT 1
	`), accountID, databaseID, code).Scan(
		&out.ID, &out.AccountID, &out.DatabaseID, &out.Barcode, &out.AccurateItemID,
		&out.ItemNo, &out.ItemName, &out.UnitName, &out.QtyPerScan, &isCarton,
		&out.Notes, &out.CreatedBy, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ItemBarcode{}, ErrNotFound
		}
		return model.ItemBarcode{}, err
	}
	out.IsCarton = isCarton != 0
	out.CreatedAt = createdAt.value
	out.UpdatedAt = updatedAt.value
	return out, nil
}

// ListItemBarcodes lists barcode aliases for an account + database, optionally filtered by query.
func (s *Storage) ListItemBarcodes(ctx context.Context, accountID, databaseID int64, query string) ([]model.ItemBarcode, error) {
	q := strings.TrimSpace(query)
	sqlStr := `
		SELECT id, account_id, database_id, barcode, accurate_item_id, item_no, item_name,
		       unit_name, qty_per_scan, is_carton, notes, created_by, created_at, updated_at
		FROM item_barcodes
		WHERE account_id = ? AND database_id = ?`
	args := []any{accountID, databaseID}
	if q != "" {
		like := "%" + strings.ToLower(q) + "%"
		sqlStr += ` AND (LOWER(barcode) LIKE ? OR LOWER(item_no) LIKE ? OR LOWER(item_name) LIKE ?)`
		args = append(args, like, like, like)
	}
	sqlStr += ` ORDER BY updated_at DESC, id DESC LIMIT 200`

	rows, err := s.db.QueryContext(ctx, s.rebind(sqlStr), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.ItemBarcode, 0)
	for rows.Next() {
		var item model.ItemBarcode
		var isCarton int
		var createdAt, updatedAt timestampString
		if err := rows.Scan(
			&item.ID, &item.AccountID, &item.DatabaseID, &item.Barcode, &item.AccurateItemID,
			&item.ItemNo, &item.ItemName, &item.UnitName, &item.QtyPerScan, &isCarton,
			&item.Notes, &item.CreatedBy, &createdAt, &updatedAt,
		); err != nil {
			return nil, err
		}
		item.IsCarton = isCarton != 0
		item.CreatedAt = createdAt.value
		item.UpdatedAt = updatedAt.value
		out = append(out, item)
	}
	return out, rows.Err()
}

// DeleteItemBarcode removes a barcode alias by ID.
func (s *Storage) DeleteItemBarcode(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM item_barcodes WHERE id = ?`), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
