package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
)

var (
	ErrOpnameLocked    = errors.New("opname session is locked by another operator")
	ErrOpnameConflict  = errors.New("opname session conflict")
	ErrOpnameCompleted = errors.New("opname session is already completed")
)

func generateLockToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CreateOpnameSessionInput holds initial session metadata and optional preloaded SOO lines.
type CreateOpnameSessionInput struct {
	AccountID         int64
	DatabaseID        int64
	AccountName       string
	DatabaseAlias     string
	OpnameOrderID     int64
	OpnameOrderNumber string
	WarehouseID       int64
	WarehouseName     string
	BlindMode         bool
	TransDate         string
	Notes             string
	CreatedBy         string
	Lines             []OpnameLineSeed
}

// OpnameLineSeed initializes one line inside a new opname session.
type OpnameLineSeed struct {
	OrderDetailID    int64
	AccurateItemID   int64
	ItemNo           string
	ItemName         string
	UPCNo            string
	UnitID           int64
	UnitName         string
	UnitRatio        float64
	AvailableUnits   []accurate.ItemUnitOption
	ManageSN         bool
	ForceSN          bool
	ManageExpired    bool
	SerialNumberType string
	BookQty          float64
	StockFetched     bool
	MetadataFetched  bool
	Actor            string
	ScannedCode      string
}

// OpnameLinePatch updates editable fields on one opname line.
type OpnameLinePatch struct {
	CountedQty *float64
	UnitID     *int64
	UnitName   *string
	UnitRatio  *float64
	Notes      *string
}

// OpnameLineExportRecord captures the exported qty delta recorded for one line.
type OpnameLineExportRecord struct {
	LineID      int64
	ExportedQty float64
}

const opnameSessionColumns = `id,account_id,database_id,account_name,database_alias,opname_order_id,opname_order_number,warehouse_id,warehouse_name,blind_mode,trans_date,notes,status,type_auto_number,submit_status,unique_data_number,submit_started_unix_ms,accurate_result_id,accurate_result_number,submit_error,reviewed_by,submitted_by,reviewed_at,submitted_at,revision,locked_by,lock_token,locked_at,created_by,created_at,updated_at`

func scanOpnameSession(row receivingRow) (model.OpnameSession, error) {
	var sess model.OpnameSession
	var blind int
	var uniqueDataNumber, submitStartedUnixMS sql.NullInt64
	var reviewedAt, submittedAt, lockedAt, createdAt, updatedAt timestampString
	err := row.Scan(
		&sess.ID, &sess.AccountID, &sess.DatabaseID, &sess.AccountName, &sess.DatabaseAlias,
		&sess.OpnameOrderID, &sess.OpnameOrderNumber, &sess.WarehouseID, &sess.WarehouseName,
		&blind, &sess.TransDate, &sess.Notes, &sess.Status,
		&sess.TypeAutoNumber, &sess.SubmitStatus, &uniqueDataNumber, &submitStartedUnixMS,
		&sess.AccurateResultID, &sess.AccurateResultNumber, &sess.SubmitError,
		&sess.ReviewedBy, &sess.SubmittedBy, &reviewedAt, &submittedAt,
		&sess.Revision, &sess.LockedBy, &sess.LockToken, &lockedAt, &sess.CreatedBy, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.OpnameSession{}, ErrNotFound
	}
	if err != nil {
		return model.OpnameSession{}, err
	}
	sess.BlindMode = blind != 0
	if uniqueDataNumber.Valid {
		sess.UniqueDataNumber = uniqueDataNumber.Int64
	}
	if submitStartedUnixMS.Valid {
		sess.SubmitStartedUnixMS = submitStartedUnixMS.Int64
	}
	if sess.SubmitStatus == "" {
		sess.SubmitStatus = model.OpnameSubmitDraft
	}
	sess.ReviewedAt = reviewedAt.value
	sess.SubmittedAt = submittedAt.value
	sess.LockedAt = lockedAt.value
	sess.CreatedAt = createdAt.value
	sess.UpdatedAt = updatedAt.value
	return sess, nil
}
func (s *Storage) loadOpnameLines(ctx context.Context, q receivingQueryer, sessionID int64) ([]model.OpnameLine, error) {
	rows, err := q.QueryContext(ctx, s.rebind(`SELECT id,opname_session_id,line_order,order_detail_id,accurate_item_id,item_no,item_name,upc_no,unit_id,unit_name,unit_ratio,available_units_json,manage_sn,force_sn,manage_expired,serial_number_type,book_qty,counted_qty,exported_qty,stock_fetched_at,notes,metadata_fetched FROM opname_lines WHERE opname_session_id=? ORDER BY line_order ASC, id ASC`), sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lines := make([]model.OpnameLine, 0)
	lineIndexByID := make(map[int64]int)
	totalBaseCountedByItem := make(map[int64]float64)

	for rows.Next() {
		var line model.OpnameLine
		var unitsJSON string
		var manageSN, forceSN, manageExpired, metadataFetched int
		var bookQty float64
		var stockFetchedAt timestampString
		if err := rows.Scan(
			&line.ID, &line.OpnameSessionID, &line.LineOrder, &line.OrderDetailID, &line.AccurateItemID,
			&line.ItemNo, &line.ItemName, &line.UPCNo, &line.UnitID, &line.UnitName, &line.UnitRatio,
			&unitsJSON, &manageSN, &forceSN, &manageExpired, &line.SerialNumberType,
			&bookQty, &line.CountedQty, &line.ExportedQty, &stockFetchedAt, &line.Notes, &metadataFetched,
		); err != nil {
			return nil, err
		}
		line.ManageSN = manageSN != 0
		line.ForceSN = forceSN != 0
		line.ManageExpired = manageExpired != 0
		line.MetadataFetched = metadataFetched != 0
		line.StockFetchedAt = stockFetchedAt.value
		line.Serials = make([]model.OpnameLineSerial, 0)
		b := bookQty
		line.BookQty = &b
		if unitsJSON != "" {
			_ = json.Unmarshal([]byte(unitsJSON), &line.AvailableUnits)
		}
		if len(line.AvailableUnits) == 0 {
			line.AvailableUnits = []accurate.ItemUnitOption{{UnitID: line.UnitID, UnitName: line.UnitName, Ratio: line.UnitRatio}}
		}
		totalBaseCountedByItem[line.AccurateItemID] += line.CountedQty * line.UnitRatio
		lineIndexByID[line.ID] = len(lines)
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range lines {
		if lines[i].BookQty != nil {
			v := totalBaseCountedByItem[lines[i].AccurateItemID] - *lines[i].BookQty
			lines[i].Variance = &v
		}
	}

	if len(lines) == 0 {
		return lines, nil
	}

	sRows, err := q.QueryContext(ctx, s.rebind(`SELECT s.id,s.opname_line_id,s.serial_number,s.quantity,s.expired_date,s.created_at FROM opname_line_serials s JOIN opname_lines l ON l.id=s.opname_line_id WHERE l.opname_session_id=? ORDER BY s.id ASC`), sessionID)
	if err != nil {
		return nil, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var ser model.OpnameLineSerial
		var createdAt timestampString
		if err := sRows.Scan(&ser.ID, &ser.OpnameLineID, &ser.SerialNumber, &ser.Quantity, &ser.ExpiredDate, &createdAt); err != nil {
			return nil, err
		}
		ser.CreatedAt = createdAt.value
		if idx, ok := lineIndexByID[ser.OpnameLineID]; ok {
			lines[idx].Serials = append(lines[idx].Serials, ser)
		}
	}
	if err := sRows.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func (s *Storage) loadSingleOpnameLine(ctx context.Context, q receivingQueryer, sessionID, lineID int64) (model.OpnameLine, error) {
	var line model.OpnameLine
	var unitsJSON string
	var manageSN, forceSN, manageExpired, metadataFetched int
	var bookQty float64
	var stockFetchedAt timestampString
	err := q.QueryRowContext(ctx, s.rebind(`SELECT id,opname_session_id,line_order,order_detail_id,accurate_item_id,item_no,item_name,upc_no,unit_id,unit_name,unit_ratio,available_units_json,manage_sn,force_sn,manage_expired,serial_number_type,book_qty,counted_qty,exported_qty,stock_fetched_at,notes,metadata_fetched FROM opname_lines WHERE opname_session_id=? AND id=?`), sessionID, lineID).Scan(
		&line.ID, &line.OpnameSessionID, &line.LineOrder, &line.OrderDetailID, &line.AccurateItemID,
		&line.ItemNo, &line.ItemName, &line.UPCNo, &line.UnitID, &line.UnitName, &line.UnitRatio,
		&unitsJSON, &manageSN, &forceSN, &manageExpired, &line.SerialNumberType,
		&bookQty, &line.CountedQty, &line.ExportedQty, &stockFetchedAt, &line.Notes, &metadataFetched,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.OpnameLine{}, ErrNotFound
		}
		return model.OpnameLine{}, err
	}
	line.ManageSN = manageSN != 0
	line.ForceSN = forceSN != 0
	line.ManageExpired = manageExpired != 0
	line.MetadataFetched = metadataFetched != 0
	line.StockFetchedAt = stockFetchedAt.value
	line.Serials = make([]model.OpnameLineSerial, 0)
	b := bookQty
	line.BookQty = &b
	if unitsJSON != "" {
		_ = json.Unmarshal([]byte(unitsJSON), &line.AvailableUnits)
	}
	if len(line.AvailableUnits) == 0 {
		line.AvailableUnits = []accurate.ItemUnitOption{{UnitID: line.UnitID, UnitName: line.UnitName, Ratio: line.UnitRatio}}
	}

	var totalBase float64
	if err := q.QueryRowContext(ctx, s.rebind(`SELECT COALESCE(SUM(counted_qty * unit_ratio), 0) FROM opname_lines WHERE opname_session_id=? AND accurate_item_id=?`), sessionID, line.AccurateItemID).Scan(&totalBase); err != nil {
		return model.OpnameLine{}, err
	}
	v := totalBase - *line.BookQty
	line.Variance = &v

	sRows, err := q.QueryContext(ctx, s.rebind(`SELECT id,opname_line_id,serial_number,quantity,expired_date,created_at FROM opname_line_serials WHERE opname_line_id=? ORDER BY id ASC`), lineID)
	if err != nil {
		return model.OpnameLine{}, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var ser model.OpnameLineSerial
		var createdAt timestampString
		if err := sRows.Scan(&ser.ID, &ser.OpnameLineID, &ser.SerialNumber, &ser.Quantity, &ser.ExpiredDate, &createdAt); err != nil {
			return model.OpnameLine{}, err
		}
		ser.CreatedAt = createdAt.value
		line.Serials = append(line.Serials, ser)
	}
	if err := sRows.Err(); err != nil {
		return model.OpnameLine{}, err
	}
	return line, nil
}

// EnrichOpnameLineMetadata persists lazy-fetched Accurate item metadata onto an existing opname_lines row.
func (s *Storage) EnrichOpnameLineMetadata(ctx context.Context, sessionID, accurateItemID int64, detail accurate.OpnameItemDetail) error {
	unitsJSON := encodeUnitsJSON(detail.Units, 0, "", 1)
	_, err := s.db.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET available_units_json=?, manage_sn=?, force_sn=?, manage_expired=?, serial_number_type=?, book_qty=?, metadata_fetched=1, stock_fetched_at=CURRENT_TIMESTAMP WHERE opname_session_id=? AND accurate_item_id=?`),
		unitsJSON, boolToInt(detail.ManageSN), boolToInt(detail.ForceSN), boolToInt(detail.ManageExpired), detail.SerialNumberType, detail.WarehouseStock, sessionID, accurateItemID,
	)
	return err
}

func (s *Storage) loadOpnameExportBatches(ctx context.Context, q receivingQueryer, sessionID int64) ([]model.OpnameExportBatch, error) {
	rows, err := q.QueryContext(ctx, s.rebind(`SELECT id,opname_session_id,mode,row_count,exported_by,created_at FROM opname_export_batches WHERE opname_session_id=? ORDER BY id DESC LIMIT 20`), sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	batches := make([]model.OpnameExportBatch, 0)
	for rows.Next() {
		var b model.OpnameExportBatch
		var createdAt timestampString
		if err := rows.Scan(&b.ID, &b.OpnameSessionID, &b.Mode, &b.RowCount, &b.ExportedBy, &createdAt); err != nil {
			return nil, err
		}
		b.CreatedAt = createdAt.value
		batches = append(batches, b)
	}
	return batches, rows.Err()
}

func (s *Storage) getOpnameSession(ctx context.Context, q receivingQueryer, id int64, lockToken string, withDetails bool) (model.OpnameSession, error) {
	sess, err := scanOpnameSession(q.QueryRowContext(ctx, s.rebind(`SELECT `+opnameSessionColumns+` FROM opname_sessions WHERE id=?`), id))
	if err != nil {
		return model.OpnameSession{}, err
	}
	sess.IsLockOwner = lockToken != "" && sess.LockToken != "" && lockToken == sess.LockToken
	if !withDetails {
		return sess, nil
	}
	sess.Lines, err = s.loadOpnameLines(ctx, q, id)
	if err != nil {
		return model.OpnameSession{}, err
	}
	sess.ExportBatches, err = s.loadOpnameExportBatches(ctx, q, id)
	if err != nil {
		return model.OpnameSession{}, err
	}
	sess.ScanEvents, err = s.loadOpnameScanEvents(ctx, q, id, 100)
	if err != nil {
		return model.OpnameSession{}, err
	}
	return sess, nil
}

func (s *Storage) loadOpnameScanEvents(ctx context.Context, q receivingQueryer, sessionID int64, limit int) ([]model.OpnameScanEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := q.QueryContext(ctx, s.rebind(`SELECT id,opname_session_id,opname_line_id,accurate_item_id,item_no,unit_name,scanned_code,delta_qty,actor,created_at FROM opname_scan_events WHERE opname_session_id=? ORDER BY id DESC LIMIT ?`), sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]model.OpnameScanEvent, 0)
	for rows.Next() {
		var ev model.OpnameScanEvent
		var createdAt timestampString
		if err := rows.Scan(&ev.ID, &ev.OpnameSessionID, &ev.OpnameLineID, &ev.AccurateItemID, &ev.ItemNo, &ev.UnitName, &ev.ScannedCode, &ev.DeltaQty, &ev.Actor, &createdAt); err != nil {
			return nil, err
		}
		ev.CreatedAt = createdAt.value
		events = append(events, ev)
	}
	return events, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func encodeUnitsJSON(units []accurate.ItemUnitOption, fallbackID int64, fallbackName string, fallbackRatio float64) string {
	if len(units) == 0 && fallbackName != "" {
		if fallbackRatio <= 0 {
			fallbackRatio = 1
		}
		units = []accurate.ItemUnitOption{{UnitID: fallbackID, UnitName: fallbackName, Ratio: fallbackRatio}}
	}
	raw, err := json.Marshal(units)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// CreateOpnameSession persists a new Stock Opname session and acquires the initial operator lease lock.
func (s *Storage) CreateOpnameSession(ctx context.Context, in CreateOpnameSessionInput) (model.OpnameSession, string, error) {
	token, err := generateLockToken()
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, s.rebind(`INSERT INTO opname_sessions(account_id,database_id,account_name,database_alias,opname_order_id,opname_order_number,warehouse_id,warehouse_name,blind_mode,trans_date,notes,status,revision,locked_by,lock_token,locked_at,created_by) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,CURRENT_TIMESTAMP,?) RETURNING id`),
		in.AccountID, in.DatabaseID, in.AccountName, in.DatabaseAlias,
		in.OpnameOrderID, in.OpnameOrderNumber, in.WarehouseID, in.WarehouseName,
		boolToInt(in.BlindMode), in.TransDate, in.Notes, string(model.OpnameStatusActive),
		in.CreatedBy, token, in.CreatedBy,
	).Scan(&id)
	if err != nil {
		return model.OpnameSession{}, "", err
	}

	for idx, line := range in.Lines {
		ratio := line.UnitRatio
		if ratio <= 0 {
			ratio = 1
		}
		unitsJSON := encodeUnitsJSON(line.AvailableUnits, line.UnitID, line.UnitName, ratio)
		if line.StockFetched {
			_, err = tx.ExecContext(ctx, s.rebind(`INSERT INTO opname_lines(opname_session_id,line_order,order_detail_id,accurate_item_id,item_no,item_name,upc_no,unit_id,unit_name,unit_ratio,available_units_json,manage_sn,force_sn,manage_expired,serial_number_type,book_qty,counted_qty,exported_qty,stock_fetched_at,notes) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,0,CURRENT_TIMESTAMP,'')`),
				id, idx, line.OrderDetailID, line.AccurateItemID, line.ItemNo, line.ItemName, line.UPCNo,
				line.UnitID, line.UnitName, ratio, unitsJSON,
				boolToInt(line.ManageSN), boolToInt(line.ForceSN), boolToInt(line.ManageExpired), line.SerialNumberType,
				line.BookQty,
			)
		} else {
			_, err = tx.ExecContext(ctx, s.rebind(`INSERT INTO opname_lines(opname_session_id,line_order,order_detail_id,accurate_item_id,item_no,item_name,upc_no,unit_id,unit_name,unit_ratio,available_units_json,manage_sn,force_sn,manage_expired,serial_number_type,book_qty,counted_qty,exported_qty,notes) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,0,'')`),
				id, idx, line.OrderDetailID, line.AccurateItemID, line.ItemNo, line.ItemName, line.UPCNo,
				line.UnitID, line.UnitName, ratio, unitsJSON,
				boolToInt(line.ManageSN), boolToInt(line.ForceSN), boolToInt(line.ManageExpired), line.SerialNumberType,
				line.BookQty,
			)
		}
		if err != nil {
			return model.OpnameSession{}, "", err
		}
	}

	sess, err := s.getOpnameSession(ctx, tx, id, token, true)
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	if err = tx.Commit(); err != nil {
		return model.OpnameSession{}, "", err
	}
	return sess, token, nil
}

// ListOpnameSessions returns up to 25 newest session headers.
func (s *Storage) ListOpnameSessions(ctx context.Context, page int, lockToken string) ([]model.OpnameSession, bool, error) {
	if page < 1 {
		page = 1
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT `+opnameSessionColumns+` FROM opname_sessions ORDER BY id DESC LIMIT 26 OFFSET ?`), (page-1)*25)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]model.OpnameSession, 0, 25)
	for rows.Next() {
		sess, err := scanOpnameSession(rows)
		if err != nil {
			return nil, false, err
		}
		sess.IsLockOwner = lockToken != "" && sess.LockToken != "" && lockToken == sess.LockToken
		items = append(items, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > 25
	if hasMore {
		items = items[:25]
	}
	return items, hasMore, nil
}

// GetOpnameSession loads a session with all lines, serials, and export history.
func (s *Storage) GetOpnameSession(ctx context.Context, id int64, lockToken string) (model.OpnameSession, error) {
	tx, err := s.beginReadTx(ctx)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()
	return s.getOpnameSession(ctx, tx, id, lockToken, true)
}

func (s *Storage) assertOpnameLockTx(ctx context.Context, tx *sql.Tx, sessionID int64, lockToken string) (model.OpnameSession, error) {
	sess, err := s.getOpnameSession(ctx, tx, sessionID, lockToken, false)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if sess.Status == model.OpnameStatusCompleted || (sess.SubmitStatus != model.OpnameSubmitDraft && sess.SubmitStatus != model.OpnameSubmitFailed && sess.SubmitStatus != "") {
		return model.OpnameSession{}, ErrOpnameCompleted
	}
	if lockToken == "" || sess.LockToken == "" || lockToken != sess.LockToken {
		return model.OpnameSession{}, fmt.Errorf("%w: locked by %s", ErrOpnameLocked, sess.LockedBy)
	}
	return sess, nil
}

// TakeOverOpnameLock transfers the operator lease lock to actor and issues a fresh lock token.
func (s *Storage) TakeOverOpnameLock(ctx context.Context, sessionID int64, actor string, allowOtherUser bool) (model.OpnameSession, string, error) {
	token, err := generateLockToken()
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	defer tx.Rollback()

	sess, err := s.getOpnameSession(ctx, tx, sessionID, "", false)
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	if sess.Status == model.OpnameStatusCompleted || (sess.SubmitStatus != model.OpnameSubmitDraft && sess.SubmitStatus != model.OpnameSubmitFailed && sess.SubmitStatus != "") {
		return model.OpnameSession{}, "", ErrOpnameCompleted
	}
	if sess.LockedBy != "" && !strings.EqualFold(sess.LockedBy, actor) && !allowOtherUser {
		return model.OpnameSession{}, "", fmt.Errorf("%w: locked by %s", ErrOpnameLocked, sess.LockedBy)
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET locked_by=?, lock_token=?, locked_at=CURRENT_TIMESTAMP, revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=?`), actor, token, sessionID); err != nil {
		return model.OpnameSession{}, "", err
	}
	updated, err := s.getOpnameSession(ctx, tx, sessionID, token, true)
	if err != nil {
		return model.OpnameSession{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, "", err
	}
	return updated, token, nil
}

// SetOpnameBlindMode toggles Blind Mode for a session (enforced by opname:review in API).
func (s *Storage) SetOpnameBlindMode(ctx context.Context, sessionID int64, blindMode bool, lockToken string) (model.OpnameSession, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()
	if _, err := s.getOpnameSession(ctx, tx, sessionID, lockToken, false); err != nil {
		return model.OpnameSession{}, err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET blind_mode=?, revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=?`), boolToInt(blindMode), sessionID); err != nil {
		return model.OpnameSession{}, err
	}
	sess, err := s.getOpnameSession(ctx, tx, sessionID, lockToken, true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return sess, nil
}

// CompleteOpnameSession marks a session completed or reopens it to active.
func (s *Storage) CompleteOpnameSession(ctx context.Context, sessionID int64, lockToken string, completed bool) (model.OpnameSession, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()
	sess, err := s.getOpnameSession(ctx, tx, sessionID, lockToken, false)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if lockToken == "" || sess.LockToken == "" || lockToken != sess.LockToken {
		return model.OpnameSession{}, fmt.Errorf("%w: locked by %s", ErrOpnameLocked, sess.LockedBy)
	}
	if sess.SubmitStatus == model.OpnameSubmitSubmitting || sess.SubmitStatus == model.OpnameSubmitSubmitted || sess.SubmitStatus == model.OpnameSubmitUnknown {
		return model.OpnameSession{}, fmt.Errorf("%w: session is already submitted or pending reconciliation", ErrOpnameConflict)
	}
	nextStatus := string(model.OpnameStatusActive)
	if completed {
		nextStatus = string(model.OpnameStatusCompleted)
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET status=?, revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=?`), nextStatus, sessionID); err != nil {
			return model.OpnameSession{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET status=?, submit_status='draft', submit_error='', revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=?`), nextStatus, sessionID); err != nil {
			return model.OpnameSession{}, err
		}
	}
	updated, err := s.getOpnameSession(ctx, tx, sessionID, lockToken, true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return updated, nil
}

// ScanOpnameItem atomically increments counted_qty on an existing (item, unit) line
// or inserts a new line with cached warehouse book_qty.
func (s *Storage) ScanOpnameItem(ctx context.Context, sessionID int64, lockToken string, seed OpnameLineSeed, deltaQty float64) (model.OpnameLine, error) {
	if deltaQty <= 0 {
		deltaQty = 1
	}
	if s.dialect == "sqlite" {
		s.opnameScanMu.Lock()
		defer s.opnameScanMu.Unlock()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameLine{}, err
	}
	defer tx.Rollback()
	if s.dialect == "postgres" {
		var lockedID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM opname_sessions WHERE id=$1 FOR UPDATE`, sessionID).Scan(&lockedID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return model.OpnameLine{}, ErrNotFound
			}
			return model.OpnameLine{}, err
		}
	}
	if _, err := s.assertOpnameLockTx(ctx, tx, sessionID, lockToken); err != nil {
		return model.OpnameLine{}, err
	}

	var existingID int64
	err = tx.QueryRowContext(ctx, s.rebind(`SELECT id FROM opname_lines WHERE opname_session_id=? AND accurate_item_id=? AND unit_name=?`), sessionID, seed.AccurateItemID, seed.UnitName).Scan(&existingID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return model.OpnameLine{}, err
	}

	if errors.Is(err, sql.ErrNoRows) {
		var maxOrder int
		if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COALESCE(MAX(line_order), -1) FROM opname_lines WHERE opname_session_id=?`), sessionID).Scan(&maxOrder); err != nil {
			return model.OpnameLine{}, err
		}
		ratio := seed.UnitRatio
		if ratio <= 0 {
			ratio = 1
		}
		unitsJSON := encodeUnitsJSON(seed.AvailableUnits, seed.UnitID, seed.UnitName, ratio)
		err = tx.QueryRowContext(ctx, s.rebind(`INSERT INTO opname_lines(opname_session_id,line_order,order_detail_id,accurate_item_id,item_no,item_name,upc_no,unit_id,unit_name,unit_ratio,available_units_json,manage_sn,force_sn,manage_expired,serial_number_type,book_qty,counted_qty,exported_qty,stock_fetched_at,notes,metadata_fetched) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,CURRENT_TIMESTAMP,'',?) RETURNING id`),
			sessionID, maxOrder+1, seed.OrderDetailID, seed.AccurateItemID, seed.ItemNo, seed.ItemName, seed.UPCNo,
			seed.UnitID, seed.UnitName, ratio, unitsJSON,
			boolToInt(seed.ManageSN), boolToInt(seed.ForceSN), boolToInt(seed.ManageExpired), seed.SerialNumberType,
			seed.BookQty, deltaQty, boolToInt(seed.MetadataFetched),
		).Scan(&existingID)
		if err != nil {
			return model.OpnameLine{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET counted_qty=counted_qty+? WHERE id=?`), deltaQty, existingID); err != nil {
			return model.OpnameLine{}, err
		}
	}
	actor := strings.TrimSpace(seed.Actor)
	scannedCode := strings.TrimSpace(seed.ScannedCode)
	if scannedCode == "" {
		scannedCode = seed.ItemNo
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO opname_scan_events(opname_session_id,opname_line_id,accurate_item_id,item_no,unit_name,scanned_code,delta_qty,actor) VALUES(?,?,?,?,?,?,?,?)`),
		sessionID, existingID, seed.AccurateItemID, seed.ItemNo, seed.UnitName, scannedCode, deltaQty, actor,
	); err != nil {
		return model.OpnameLine{}, err
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET updated_at=CURRENT_TIMESTAMP WHERE id=?`), sessionID); err != nil {
		return model.OpnameLine{}, err
	}

	line, err := s.loadSingleOpnameLine(ctx, tx, sessionID, existingID)
	if err != nil {
		return model.OpnameLine{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameLine{}, err
	}
	return line, nil
}

// UpdateOpnameLine updates counted_qty, unit, and/or trace notes on an opname line.
func (s *Storage) UpdateOpnameLine(ctx context.Context, sessionID, lineID int64, lockToken string, patch OpnameLinePatch) (model.OpnameLine, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameLine{}, err
	}
	defer tx.Rollback()

	if _, err := s.assertOpnameLockTx(ctx, tx, sessionID, lockToken); err != nil {
		return model.OpnameLine{}, err
	}

	var curItemID, curUnitID int64
	var curUnitName, curNotes string
	var curRatio, curCounted float64
	err = tx.QueryRowContext(ctx, s.rebind(`SELECT accurate_item_id,unit_id,unit_name,unit_ratio,counted_qty,notes FROM opname_lines WHERE id=? AND opname_session_id=?`), lineID, sessionID).Scan(&curItemID, &curUnitID, &curUnitName, &curRatio, &curCounted, &curNotes)
	if errors.Is(err, sql.ErrNoRows) {
		return model.OpnameLine{}, ErrNotFound
	}
	if err != nil {
		return model.OpnameLine{}, err
	}

	if patch.CountedQty != nil {
		if *patch.CountedQty < 0 {
			return model.OpnameLine{}, fmt.Errorf("counted_qty cannot be negative")
		}
		curCounted = *patch.CountedQty
	}
	if patch.UnitName != nil && strings.TrimSpace(*patch.UnitName) != "" {
		nextUnit := strings.TrimSpace(*patch.UnitName)
		if !strings.EqualFold(nextUnit, curUnitName) {
			var collision int64
			err := tx.QueryRowContext(ctx, s.rebind(`SELECT id FROM opname_lines WHERE opname_session_id=? AND accurate_item_id=? AND unit_name=? AND id<>?`), sessionID, curItemID, nextUnit, lineID).Scan(&collision)
			if err == nil {
				return model.OpnameLine{}, fmt.Errorf("%w: unit %s already exists for this item", ErrOpnameConflict, nextUnit)
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return model.OpnameLine{}, err
			}
		}
		curUnitName = nextUnit
	}
	if patch.UnitID != nil {
		curUnitID = *patch.UnitID
	}
	if patch.UnitRatio != nil && *patch.UnitRatio > 0 {
		curRatio = *patch.UnitRatio
	}
	if patch.Notes != nil {
		curNotes = *patch.Notes
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET unit_id=?, unit_name=?, unit_ratio=?, counted_qty=?, notes=? WHERE id=?`), curUnitID, curUnitName, curRatio, curCounted, curNotes, lineID); err != nil {
		return model.OpnameLine{}, err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET updated_at=CURRENT_TIMESTAMP WHERE id=?`), sessionID); err != nil {
		return model.OpnameLine{}, err
	}

	lines, err := s.loadOpnameLines(ctx, tx, sessionID)
	if err != nil {
		return model.OpnameLine{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameLine{}, err
	}
	for _, l := range lines {
		if l.ID == lineID {
			return l, nil
		}
	}
	return model.OpnameLine{}, ErrNotFound
}

// SetOpnameLineSerials replaces the serial/batch entries on a line and optionally syncs counted_qty.
func (s *Storage) SetOpnameLineSerials(ctx context.Context, sessionID, lineID int64, lockToken string, serials []model.OpnameLineSerial, syncCount bool) (model.OpnameLine, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameLine{}, err
	}
	defer tx.Rollback()

	if _, err := s.assertOpnameLockTx(ctx, tx, sessionID, lockToken); err != nil {
		return model.OpnameLine{}, err
	}

	var exists int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM opname_lines WHERE id=? AND opname_session_id=?`), lineID, sessionID).Scan(&exists); err != nil {
		return model.OpnameLine{}, err
	}
	if exists == 0 {
		return model.OpnameLine{}, ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM opname_line_serials WHERE opname_line_id=?`), lineID); err != nil {
		return model.OpnameLine{}, err
	}

	seen := make(map[string]struct{})
	totalQty := 0.0
	for _, ser := range serials {
		num := strings.TrimSpace(ser.SerialNumber)
		if num == "" {
			continue
		}
		key := strings.ToUpper(num)
		if _, dup := seen[key]; dup {
			return model.OpnameLine{}, fmt.Errorf("%w: duplicate serial/batch %s", ErrOpnameConflict, num)
		}
		seen[key] = struct{}{}
		qty := ser.Quantity
		if qty <= 0 {
			qty = 1
		}
		totalQty += qty
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO opname_line_serials(opname_line_id,serial_number,quantity,expired_date) VALUES(?,?,?,?)`), lineID, num, qty, strings.TrimSpace(ser.ExpiredDate)); err != nil {
			return model.OpnameLine{}, err
		}
	}

	if syncCount {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET counted_qty=? WHERE id=?`), totalQty, lineID); err != nil {
			return model.OpnameLine{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET updated_at=CURRENT_TIMESTAMP WHERE id=?`), sessionID); err != nil {
		return model.OpnameLine{}, err
	}

	lines, err := s.loadOpnameLines(ctx, tx, sessionID)
	if err != nil {
		return model.OpnameLine{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameLine{}, err
	}
	for _, l := range lines {
		if l.ID == lineID {
			return l, nil
		}
	}
	return model.OpnameLine{}, ErrNotFound
}

// RefreshOpnameItemStock updates cached book_qty and item metadata for all lines of an item in a session.
func (s *Storage) RefreshOpnameItemStock(ctx context.Context, sessionID int64, detail accurate.OpnameItemDetail) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	unitsJSON := encodeUnitsJSON(detail.Units, 0, "", 1)
	if len(detail.Units) > 0 {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET book_qty=?, available_units_json=?, manage_sn=?, force_sn=?, manage_expired=?, serial_number_type=?, stock_fetched_at=CURRENT_TIMESTAMP WHERE opname_session_id=? AND accurate_item_id=?`),
			detail.WarehouseStock, unitsJSON, boolToInt(detail.ManageSN), boolToInt(detail.ForceSN), boolToInt(detail.ManageExpired), detail.SerialNumberType,
			sessionID, detail.ID,
		); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET book_qty=?, manage_sn=?, force_sn=?, manage_expired=?, serial_number_type=?, stock_fetched_at=CURRENT_TIMESTAMP WHERE opname_session_id=? AND accurate_item_id=?`),
			detail.WarehouseStock, boolToInt(detail.ManageSN), boolToInt(detail.ForceSN), boolToInt(detail.ManageExpired), detail.SerialNumberType,
			sessionID, detail.ID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FindOpnameLineByExactCode looks up an item inside the session's cached lines by exact item_no or upc_no (case-insensitive).
func (s *Storage) FindOpnameLinesByExactCode(ctx context.Context, sessionID int64, code string) ([]model.OpnameLine, error) {
	lines, err := s.loadOpnameLines(ctx, s.db, sessionID)
	if err != nil {
		return nil, err
	}
	target := strings.TrimSpace(code)
	matches := make([]model.OpnameLine, 0, 2)
	for _, l := range lines {
		if strings.EqualFold(strings.TrimSpace(l.ItemNo), target) || (l.UPCNo != "" && strings.EqualFold(strings.TrimSpace(l.UPCNo), target)) {
			matches = append(matches, l)
		}
	}
	return matches, nil
}

// RecordOpnameExportBatch records an Excel export batch and updates exported_qty on exported lines.
func (s *Storage) RecordOpnameExportBatch(ctx context.Context, sessionID int64, mode string, records []OpnameLineExportRecord, actor string) (model.OpnameExportBatch, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameExportBatch{}, err
	}
	defer tx.Rollback()

	var batchID int64
	err = tx.QueryRowContext(ctx, s.rebind(`INSERT INTO opname_export_batches(opname_session_id,mode,row_count,exported_by) VALUES(?,?,?,?) RETURNING id`), sessionID, mode, len(records), actor).Scan(&batchID)
	if err != nil {
		return model.OpnameExportBatch{}, err
	}
	for _, rec := range records {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET exported_qty=? WHERE id=? AND opname_session_id=?`), rec.ExportedQty, rec.LineID, sessionID); err != nil {
			return model.OpnameExportBatch{}, err
		}
	}
	var batch model.OpnameExportBatch
	var createdAt timestampString
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT id,opname_session_id,mode,row_count,exported_by,created_at FROM opname_export_batches WHERE id=?`), batchID).Scan(&batch.ID, &batch.OpnameSessionID, &batch.Mode, &batch.RowCount, &batch.ExportedBy, &createdAt); err != nil {
		return model.OpnameExportBatch{}, err
	}
	batch.CreatedAt = createdAt.value
	if err := tx.Commit(); err != nil {
		return model.OpnameExportBatch{}, err
	}
	return batch, nil
}

// GetOpnameWarehouseScopes returns permitted warehouses for an Accurate account+database (empty slice = unrestricted).
func (s *Storage) GetOpnameWarehouseScopes(ctx context.Context, accountID, databaseID int64) ([]model.OpnameWarehouseScope, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT account_id,database_id,warehouse_id,warehouse_name FROM opname_warehouse_scopes WHERE account_id=? AND database_id=? ORDER BY warehouse_id ASC`), accountID, databaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	scopes := make([]model.OpnameWarehouseScope, 0)
	for rows.Next() {
		var sc model.OpnameWarehouseScope
		if err := rows.Scan(&sc.AccountID, &sc.DatabaseID, &sc.WarehouseID, &sc.WarehouseName); err != nil {
			return nil, err
		}
		scopes = append(scopes, sc)
	}
	return scopes, rows.Err()
}

// SetOpnameWarehouseScopes replaces the warehouse restrictions for an Accurate account+database.
func (s *Storage) SetOpnameWarehouseScopes(ctx context.Context, accountID, databaseID int64, scopes []model.OpnameWarehouseScope) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM opname_warehouse_scopes WHERE account_id=? AND database_id=?`), accountID, databaseID); err != nil {
		return err
	}
	for _, sc := range scopes {
		if sc.WarehouseID <= 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO opname_warehouse_scopes(account_id,database_id,warehouse_id,warehouse_name) VALUES(?,?,?,?)`), accountID, databaseID, sc.WarehouseID, sc.WarehouseName); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListOpnameScanEvents returns the latest scan events for an opname session.
func (s *Storage) ListOpnameScanEvents(ctx context.Context, sessionID int64, limit int) ([]model.OpnameScanEvent, error) {
	if _, err := s.getOpnameSession(ctx, s.db, sessionID, "", false); err != nil {
		return nil, err
	}
	return s.loadOpnameScanEvents(ctx, s.db, sessionID, limit)
}

// BindOpnameOrder attaches a Perintah Stok Opname to an active draft session and merges expected SOO lines.
func (s *Storage) BindOpnameOrder(ctx context.Context, sessionID int64, lockToken string, orderID int64, orderNumber string, transDate string, lines []OpnameLineSeed) (model.OpnameSession, error) {
	if orderID <= 0 || strings.TrimSpace(orderNumber) == "" {
		return model.OpnameSession{}, fmt.Errorf("%w: opname_order_id and opname_order_number are required", ErrOpnameConflict)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()

	if _, err := s.assertOpnameLockTx(ctx, tx, sessionID, lockToken); err != nil {
		return model.OpnameSession{}, err
	}

	if strings.TrimSpace(transDate) != "" {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET opname_order_id=?, opname_order_number=?, trans_date=CASE WHEN trans_date='' THEN ? ELSE trans_date END, revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=?`), orderID, strings.TrimSpace(orderNumber), strings.TrimSpace(transDate), sessionID); err != nil {
			return model.OpnameSession{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET opname_order_id=?, opname_order_number=?, revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=?`), orderID, strings.TrimSpace(orderNumber), sessionID); err != nil {
			return model.OpnameSession{}, err
		}
	}

	var maxOrder int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COALESCE(MAX(line_order), -1) FROM opname_lines WHERE opname_session_id=?`), sessionID).Scan(&maxOrder); err != nil {
		return model.OpnameSession{}, err
	}

	for _, line := range lines {
		res, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_lines SET order_detail_id=?, book_qty=?, stock_fetched_at=CURRENT_TIMESTAMP WHERE opname_session_id=? AND accurate_item_id=?`),
			line.OrderDetailID, line.BookQty, sessionID, line.AccurateItemID,
		)
		if err != nil {
			return model.OpnameSession{}, err
		}
		aff, err := res.RowsAffected()
		if err != nil {
			return model.OpnameSession{}, err
		}
		if aff > 0 {
			continue
		}
		maxOrder++
		ratio := line.UnitRatio
		if ratio <= 0 {
			ratio = 1
		}
		unitsJSON := encodeUnitsJSON(line.AvailableUnits, line.UnitID, line.UnitName, ratio)
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO opname_lines(opname_session_id,line_order,order_detail_id,accurate_item_id,item_no,item_name,upc_no,unit_id,unit_name,unit_ratio,available_units_json,manage_sn,force_sn,manage_expired,serial_number_type,book_qty,counted_qty,exported_qty,stock_fetched_at,notes) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,0,CURRENT_TIMESTAMP,'')`),
			sessionID, maxOrder, line.OrderDetailID, line.AccurateItemID, line.ItemNo, line.ItemName, line.UPCNo,
			line.UnitID, line.UnitName, ratio, unitsJSON,
			boolToInt(line.ManageSN), boolToInt(line.ForceSN), boolToInt(line.ManageExpired), line.SerialNumberType,
			line.BookQty,
		); err != nil {
			return model.OpnameSession{}, err
		}
	}

	updated, err := s.getOpnameSession(ctx, tx, sessionID, lockToken, true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return updated, nil
}

// ReviewOpnameSession marks a draft/failed opname session reviewed and freezes edits for direct submit.
func (s *Storage) ReviewOpnameSession(ctx context.Context, sessionID, revision, typeAutoNumber int64, transDate, notes, actor string) (model.OpnameSession, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET status='completed', submit_status='reviewed', type_auto_number=CASE WHEN ?>0 THEN ? ELSE type_auto_number END, trans_date=CASE WHEN ?<>'' THEN ? ELSE trans_date END, notes=?, reviewed_by=?, reviewed_at=CURRENT_TIMESTAMP, submit_error='', revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND submit_status IN ('draft','submit_failed')`),
		typeAutoNumber, typeAutoNumber, strings.TrimSpace(transDate), strings.TrimSpace(transDate), notes, actor, sessionID, revision,
	)
	if err != nil {
		return model.OpnameSession{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.OpnameSession{}, err
	}
	if changed != 1 {
		return model.OpnameSession{}, fmt.Errorf("%w: session changed or cannot be reviewed", ErrOpnameConflict)
	}
	sess, err := s.getOpnameSession(ctx, tx, sessionID, "", true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return sess, nil
}

// ClaimOpnameSubmission durably allocates a monotonic unique_data_number before posting to Accurate.
func (s *Storage) ClaimOpnameSubmission(ctx context.Context, sessionID, revision, typeAutoNumber int64, actor string, now time.Time) (model.OpnameSession, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()
	if s.dialect == "postgres" {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(748392610137)`); err != nil {
			return model.OpnameSession{}, err
		}
	}
	millis := now.UnixMilli()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET unique_data_number=CASE WHEN (SELECT COALESCE(MAX(unique_data_number),0)+1 FROM opname_sessions) > ? THEN (SELECT COALESCE(MAX(unique_data_number),0)+1 FROM opname_sessions) ELSE ? END, type_auto_number=CASE WHEN ?>0 THEN ? ELSE type_auto_number END, submit_status='submitting', revision=revision+1, submitted_by=?, submit_started_unix_ms=?, accurate_result_id=0, accurate_result_number='', submit_error='', submitted_at=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND submit_status='reviewed'`),
		millis, millis, typeAutoNumber, typeAutoNumber, actor, millis, sessionID, revision,
	)
	if err != nil {
		return model.OpnameSession{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.OpnameSession{}, err
	}
	if changed != 1 {
		return model.OpnameSession{}, fmt.Errorf("%w: session changed or is not reviewed", ErrOpnameConflict)
	}
	sess, err := s.getOpnameSession(ctx, tx, sessionID, "", true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return sess, nil
}

// FinishOpnameSubmission persists the verified terminal outcome of an opname submission claim.
func (s *Storage) FinishOpnameSubmission(ctx context.Context, sessionID, revision int64, from, to model.OpnameSubmitStatus, resultID int64, resultNumber, reason string) (model.OpnameSession, error) {
	if from != model.OpnameSubmitSubmitting && from != model.OpnameSubmitUnknown {
		return model.OpnameSession{}, fmt.Errorf("invalid opname submission source status %q", from)
	}
	if to != model.OpnameSubmitSubmitted && to != model.OpnameSubmitFailed && to != model.OpnameSubmitUnknown && to != model.OpnameSubmitReviewed {
		return model.OpnameSession{}, fmt.Errorf("invalid opname submission target status %q", to)
	}
	if to == model.OpnameSubmitSubmitted && (resultID <= 0 || resultNumber == "") {
		return model.OpnameSession{}, fmt.Errorf("submitted opname result identity is incomplete")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET submit_status=?, revision=revision+1, accurate_result_id=?, accurate_result_number=?, submit_error=?, submitted_at=CASE WHEN ?='submitted' THEN CURRENT_TIMESTAMP ELSE submitted_at END, updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND submit_status=?`),
		string(to), resultID, resultNumber, reason, string(to), sessionID, revision, string(from),
	)
	if err != nil {
		return model.OpnameSession{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.OpnameSession{}, err
	}
	if changed != 1 {
		return model.OpnameSession{}, fmt.Errorf("%w: session changed during submit finalization", ErrOpnameConflict)
	}
	sess, err := s.getOpnameSession(ctx, tx, sessionID, "", true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return sess, nil
}

// RecoverStaleOpnameClaim marks an old in-flight POST outcome as submit_unknown without allowing another POST.
func (s *Storage) RecoverStaleOpnameClaim(ctx context.Context, sessionID, revision int64, now time.Time) (model.OpnameSession, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.OpnameSession{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.rebind(`UPDATE opname_sessions SET submit_status='submit_unknown', revision=revision+1, updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=? AND submit_status='submitting' AND submit_started_unix_ms<=?`),
		sessionID, revision, now.Add(-120*time.Second).UnixMilli(),
	)
	if err != nil {
		return model.OpnameSession{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return model.OpnameSession{}, err
	}
	if changed != 1 {
		return model.OpnameSession{}, fmt.Errorf("%w: opname submission is not stale", ErrOpnameConflict)
	}
	sess, err := s.getOpnameSession(ctx, tx, sessionID, "", true)
	if err != nil {
		return model.OpnameSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.OpnameSession{}, err
	}
	return sess, nil
}
