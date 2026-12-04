package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
)

// ErrReceivingConflict is returned when a receiving log changed or cannot make a requested transition.
var ErrReceivingConflict = errors.New("receiving log changed or cannot transition")

const receivingLogColumns = `id,account_id,database_id,account_name,database_alias,vendor_id,vendor_no,supplier_name,warehouse_id,warehouse_name,type_auto_number,surat_jalan_no,receive_date,is_sample,notes,status,revision,unique_data_number,submit_started_unix_ms,bg_pid,accurate_receipt_id,accurate_receipt_number,submit_error,created_by,reviewed_by,submitted_by,reviewed_at,submitted_at,created_at,updated_at`

type receivingRow interface{ Scan(...any) error }
type receivingQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func scanReceivingLog(row receivingRow) (model.ReceivingLog, error) {
	var log model.ReceivingLog
	var sample int
	var uniqueDataNumber, submitStartedUnixMS sql.NullInt64
	var reviewedAt, submittedAt, createdAt, updatedAt timestampString
	err := row.Scan(
		&log.ID, &log.AccountID, &log.DatabaseID, &log.AccountName, &log.DatabaseAlias,
		&log.VendorID, &log.VendorNo, &log.SupplierName, &log.WarehouseID, &log.WarehouseName,
		&log.TypeAutoNumber, &log.SuratJalanNo, &log.ReceiveDate, &sample, &log.Notes,
		&log.Status, &log.Revision, &uniqueDataNumber, &submitStartedUnixMS, &log.BGPID, &log.AccurateReceiptID, &log.AccurateReceiptNumber, &log.SubmitError,
		&log.CreatedBy, &log.ReviewedBy, &log.SubmittedBy, &reviewedAt, &submittedAt, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ReceivingLog{}, ErrNotFound
	}
	if err != nil {
		return model.ReceivingLog{}, err
	}
	log.IsSample = sample != 0
	if uniqueDataNumber.Valid {
		log.UniqueDataNumber = uniqueDataNumber.Int64
	}
	if submitStartedUnixMS.Valid {
		log.SubmitStartedUnixMS = submitStartedUnixMS.Int64
	}
	log.ReviewedAt = reviewedAt.value
	log.SubmittedAt = submittedAt.value
	log.CreatedAt = createdAt.value
	log.UpdatedAt = updatedAt.value
	return log, nil
}

func scanReceivingLines(rows *sql.Rows) ([]model.ReceivingLine, error) {
	lines := make([]model.ReceivingLine, 0)
	for rows.Next() {
		var line model.ReceivingLine
		var expected sql.NullFloat64
		if err := rows.Scan(&line.AccurateItemID, &line.ItemNo, &line.ItemName, &line.UnitName, &expected, &line.CartonCount, &line.PieceCount, &line.ReceivedQty, &line.LabelCopies, &line.Notes); err != nil {
			return nil, err
		}
		if expected.Valid {
			value := expected.Float64
			line.ExpectedQty = &value
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func (s *Storage) getReceivingLog(ctx context.Context, q receivingQueryer, id int64, lines bool) (model.ReceivingLog, error) {
	log, err := scanReceivingLog(q.QueryRowContext(ctx, s.rebind(`SELECT `+receivingLogColumns+` FROM receiving_logs WHERE id=?`), id))
	if err != nil || !lines {
		return log, err
	}
	rows, err := q.QueryContext(ctx, s.rebind(`SELECT accurate_item_id,item_no,item_name,unit_name,expected_qty,carton_count,piece_count,received_qty,label_copies,notes FROM receiving_log_lines WHERE receiving_log_id=? ORDER BY line_order ASC`), id)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer rows.Close()
	log.Lines, err = scanReceivingLines(rows)
	return log, err
}

func (s *Storage) beginReadTx(ctx context.Context) (*sql.Tx, error) {
	options := &sql.TxOptions{ReadOnly: true}
	if s.dialect == "postgres" {
		options.Isolation = sql.LevelRepeatableRead
	}
	return s.db.BeginTx(ctx, options)
}

func (s *Storage) insertReceivingLines(ctx context.Context, tx *sql.Tx, id int64, lines []model.ReceivingLine) error {
	for order, line := range lines {
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO receiving_log_lines(receiving_log_id,line_order,accurate_item_id,item_no,item_name,unit_name,expected_qty,carton_count,piece_count,received_qty,label_copies,notes) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`), id, order, line.AccurateItemID, line.ItemNo, line.ItemName, line.UnitName, line.ExpectedQty, line.CartonCount, line.PieceCount, line.ReceivedQty, line.LabelCopies, line.Notes); err != nil {
			return err
		}
	}
	return nil
}

// CreateReceivingLog saves a local draft and its ordered lines under immutable account snapshots.
func (s *Storage) CreateReceivingLog(ctx context.Context, accountID, databaseID int64, accountName, databaseAlias, actor string, in model.ReceivingDraftInput) (model.ReceivingLog, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, s.rebind(`INSERT INTO receiving_logs(account_id,database_id,account_name,database_alias,vendor_id,vendor_no,supplier_name,warehouse_id,warehouse_name,type_auto_number,surat_jalan_no,receive_date,is_sample,notes,created_by) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`), accountID, databaseID, accountName, databaseAlias, in.VendorID, in.VendorNo, in.SupplierName, in.WarehouseID, in.WarehouseName, in.TypeAutoNumber, in.SuratJalanNo, in.ReceiveDate, in.IsSample, in.Notes, actor).Scan(&id)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = s.insertReceivingLines(ctx, tx, id, in.Lines); err != nil {
		return model.ReceivingLog{}, err
	}
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}

// ListReceivingLogs returns up to 25 newest header summaries and whether another page exists.
func (s *Storage) ListReceivingLogs(ctx context.Context, page int) ([]model.ReceivingLog, bool, error) {
	if page < 1 {
		page = 1
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT `+receivingLogColumns+` FROM receiving_logs ORDER BY id DESC LIMIT 26 OFFSET ?`), (page-1)*25)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	logs := make([]model.ReceivingLog, 0, 25)
	for rows.Next() {
		log, err := scanReceivingLog(rows)
		if err != nil {
			return nil, false, err
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(logs) > 25
	if hasMore {
		logs = logs[:25]
	}
	return logs, hasMore, nil
}

// GetReceivingLog reads a consistent header and ordered lines snapshot.
func (s *Storage) GetReceivingLog(ctx context.Context, id int64) (model.ReceivingLog, error) {
	tx, err := s.beginReadTx(ctx)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}

// UpdateReceivingLog replaces all editable draft fields and ordered lines using optimistic concurrency.
func (s *Storage) UpdateReceivingLog(ctx context.Context, id, revision int64, in model.ReceivingDraftInput) (model.ReceivingLog, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE receiving_logs SET vendor_id=?,vendor_no=?,supplier_name=?,warehouse_id=?,warehouse_name=?,type_auto_number=?,surat_jalan_no=?,receive_date=?,is_sample=?,notes=?,status='draft',revision=revision+1,reviewed_by='',reviewed_at=NULL,submitted_by='',submit_started_unix_ms=NULL,bg_pid='',accurate_receipt_id=0,accurate_receipt_number='',submit_error='',submitted_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND status IN ('draft','reviewed','submit_failed')`), in.VendorID, in.VendorNo, in.SupplierName, in.WarehouseID, in.WarehouseName, in.TypeAutoNumber, in.SuratJalanNo, in.ReceiveDate, in.IsSample, in.Notes, id, revision)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if changed != 1 {
		return model.ReceivingLog{}, ErrReceivingConflict
	}
	if _, err = tx.ExecContext(ctx, s.rebind(`DELETE FROM receiving_log_lines WHERE receiving_log_id=?`), id); err != nil {
		return model.ReceivingLog{}, err
	}
	if err = s.insertReceivingLines(ctx, tx, id, in.Lines); err != nil {
		return model.ReceivingLog{}, err
	}
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}

// ReviewReceivingLog moves a draft through its self-review gate.
func (s *Storage) ReviewReceivingLog(ctx context.Context, id, revision int64, actor string) (model.ReceivingLog, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE receiving_logs SET status='reviewed',revision=revision+1,reviewed_by=?,reviewed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND status='draft'`), actor, id, revision)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if changed != 1 {
		return model.ReceivingLog{}, ErrReceivingConflict
	}
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}

// ClaimReceivingSubmission durably allocates a monotonic key before the one allowed upstream POST.
func (s *Storage) ClaimReceivingSubmission(ctx context.Context, id, revision int64, actor string, now time.Time) (model.ReceivingLog, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	if s.dialect == "postgres" {
		if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(748392610136)`); err != nil {
			return model.ReceivingLog{}, err
		}
	}
	millis := now.UnixMilli()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE receiving_logs SET unique_data_number=CASE WHEN (SELECT COALESCE(MAX(unique_data_number),0)+1 FROM receiving_logs) > ? THEN (SELECT COALESCE(MAX(unique_data_number),0)+1 FROM receiving_logs) ELSE ? END,status='submitting',revision=revision+1,submitted_by=?,submit_started_unix_ms=?,bg_pid='',accurate_receipt_id=0,accurate_receipt_number='',submit_error='',submitted_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND status='reviewed'`), millis, millis, actor, millis, id, revision)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if changed != 1 {
		return model.ReceivingLog{}, ErrReceivingConflict
	}
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}

// SetReceivingJob persists the opaque upstream background job token without changing the claim revision.
func (s *Storage) SetReceivingJob(ctx context.Context, id, revision int64, bgPID string) error {
	result, err := s.db.ExecContext(ctx, s.rebind(`UPDATE receiving_logs SET bg_pid=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND status='submitting'`), bgPID, id, revision)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return ErrReceivingConflict
	}
	return nil
}

// FinishReceivingSubmission records the verified terminal outcome of a durable submission claim.
func (s *Storage) FinishReceivingSubmission(ctx context.Context, id, revision int64, from, to model.ReceivingStatus, receiptID int64, receiptNumber, reason string) (model.ReceivingLog, error) {
	if from != model.ReceivingSubmitting && from != model.ReceivingSubmitUnknown {
		return model.ReceivingLog{}, fmt.Errorf("invalid submission source status %q", from)
	}
	if to != model.ReceivingSubmitted && to != model.ReceivingSubmitFailed && to != model.ReceivingSubmitUnknown {
		return model.ReceivingLog{}, fmt.Errorf("invalid submission target status %q", to)
	}
	if to == model.ReceivingSubmitted && (receiptID <= 0 || receiptNumber == "") {
		return model.ReceivingLog{}, fmt.Errorf("submitted receipt identity is incomplete")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE receiving_logs SET status=?,revision=revision+1,accurate_receipt_id=?,accurate_receipt_number=?,submit_error=?,submitted_at=CASE WHEN ?='submitted' THEN CURRENT_TIMESTAMP ELSE submitted_at END,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND status=?`), to, receiptID, receiptNumber, reason, to, id, revision, from)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if changed != 1 {
		return model.ReceivingLog{}, ErrReceivingConflict
	}
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}

// RecoverStaleReceivingClaim marks an old in-flight POST outcome as unknown without allowing another POST.
func (s *Storage) RecoverStaleReceivingClaim(ctx context.Context, id, revision int64, now time.Time) (model.ReceivingLog, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE receiving_logs SET status='submit_unknown',revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND status='submitting' AND submit_started_unix_ms<=?`), id, revision, now.Add(-120*time.Second).UnixMilli())
	if err != nil {
		return model.ReceivingLog{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if changed != 1 {
		return model.ReceivingLog{}, ErrReceivingConflict
	}
	log, err := s.getReceivingLog(ctx, tx, id, true)
	if err != nil {
		return model.ReceivingLog{}, err
	}
	if err = tx.Commit(); err != nil {
		return model.ReceivingLog{}, err
	}
	return log, nil
}
