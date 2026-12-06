package storage_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
)

func TestOpnameStorageLifecycleLockSerialsAndScopes(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	// 1. Warehouse scopes
	if err := s.SetOpnameWarehouseScopes(ctx, 1, 3180031, []model.OpnameWarehouseScope{
		{AccountID: 1, DatabaseID: 3180031, WarehouseID: 100, WarehouseName: "Gudang Simulasi"},
	}); err != nil {
		t.Fatalf("SetOpnameWarehouseScopes: %v", err)
	}
	scopes, err := s.GetOpnameWarehouseScopes(ctx, 1, 3180031)
	if err != nil || len(scopes) != 1 || scopes[0].WarehouseID != 100 {
		t.Fatalf("unexpected scopes: %+v err=%v", scopes, err)
	}

	// 2. Create session with seeded line
	sess, tok1, err := s.CreateOpnameSession(ctx, storage.CreateOpnameSessionInput{
		AccountID:         1,
		DatabaseID:        3180031,
		AccountName:       "Test",
		DatabaseAlias:     "Demo CIM",
		OpnameOrderID:     53,
		OpnameOrderNumber: "OPO.00004",
		WarehouseID:       100,
		WarehouseName:     "Gudang Simulasi",
		BlindMode:         true,
		TransDate:         "2026-12-05",
		CreatedBy:         "op1@example.com",
		Lines: []storage.OpnameLineSeed{
			{
				OrderDetailID:  1,
				AccurateItemID: 200,
				ItemNo:         "SIM-STD-MU",
				ItemName:       "Multi Unit",
				UnitID:         50,
				UnitName:       "PCS",
				UnitRatio:      1,
				AvailableUnits: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}, {UnitID: 101, UnitName: "BOX", Ratio: 10}},
				BookQty:        30,
				StockFetched:   true,
			},
		},
	})
	if err != nil || tok1 == "" || !sess.IsLockOwner {
		t.Fatalf("CreateOpnameSession failed: err=%v tok=%q owner=%v", err, tok1, sess.IsLockOwner)
	}

	// 3. Atomic scan increment merges into existing (item, unit) row
	line, err := s.ScanOpnameItem(ctx, sess.ID, tok1, storage.OpnameLineSeed{
		AccurateItemID: 200, ItemNo: "SIM-STD-MU", ItemName: "Multi Unit", UnitID: 50, UnitName: "PCS", UnitRatio: 1,
	}, 2)
	if err != nil || line.CountedQty != 2 {
		t.Fatalf("expected counted_qty=2, got %+v err=%v", line, err)
	}
	line, err = s.ScanOpnameItem(ctx, sess.ID, tok1, storage.OpnameLineSeed{
		AccurateItemID: 200, ItemNo: "SIM-STD-MU", ItemName: "Multi Unit", UnitID: 50, UnitName: "PCS", UnitRatio: 1,
	}, 3)
	if err != nil || line.CountedQty != 5 {
		t.Fatalf("expected incremented counted_qty=5, got %+v err=%v", line, err)
	}

	// 4. Wrong lock token rejected
	if _, err := s.ScanOpnameItem(ctx, sess.ID, "wrong-token", storage.OpnameLineSeed{
		AccurateItemID: 200, ItemNo: "SIM-STD-MU", ItemName: "Multi Unit", UnitID: 50, UnitName: "PCS", UnitRatio: 1,
	}, 1); !errors.Is(err, storage.ErrOpnameLocked) {
		t.Fatalf("expected ErrOpnameLocked, got %v", err)
	}

	// 5. Another user without allowOtherUser cannot take over; supervisor with allowOtherUser can
	if _, _, err := s.TakeOverOpnameLock(ctx, sess.ID, "other@example.com", false); !errors.Is(err, storage.ErrOpnameLocked) {
		t.Fatalf("expected ErrOpnameLocked for other user without review perm, got %v", err)
	}
	sess2, tok2, err := s.TakeOverOpnameLock(ctx, sess.ID, "sup@example.com", true)
	if err != nil || tok2 == tok1 || sess2.LockedBy != "sup@example.com" {
		t.Fatalf("TakeOverOpnameLock failed: err=%v lockedBy=%q", err, sess2.LockedBy)
	}

	// 6. Set serials with syncCount & duplicate detection
	if _, err := s.SetOpnameLineSerials(ctx, sess.ID, line.ID, tok2, []model.OpnameLineSerial{
		{SerialNumber: "SN-1", Quantity: 1},
		{SerialNumber: "sn-1", Quantity: 1},
	}, true); !errors.Is(err, storage.ErrOpnameConflict) {
		t.Fatalf("expected ErrOpnameConflict for duplicate serial, got %v", err)
	}
	line, err = s.SetOpnameLineSerials(ctx, sess.ID, line.ID, tok2, []model.OpnameLineSerial{
		{SerialNumber: "LOT-1", Quantity: 12},
		{SerialNumber: "LOT-2", Quantity: 8},
	}, true)
	if err != nil || line.CountedQty != 20 || len(line.Serials) != 2 {
		t.Fatalf("SetOpnameLineSerials failed: err=%v line=%+v", err, line)
	}

	// 7. Export batch updates exported_qty
	batch, err := s.RecordOpnameExportBatch(ctx, sess.ID, "full", []storage.OpnameLineExportRecord{{LineID: line.ID, ExportedQty: 20}}, "sup@example.com")
	if err != nil || batch.RowCount != 1 {
		t.Fatalf("RecordOpnameExportBatch failed: err=%v batch=%+v", err, batch)
	}
	loaded, err := s.GetOpnameSession(ctx, sess.ID, tok2)
	if err != nil || len(loaded.Lines) != 1 || loaded.Lines[0].ExportedQty != 20 || len(loaded.ExportBatches) != 1 {
		t.Fatalf("unexpected reloaded session: %+v err=%v", loaded, err)
	}
}

func TestOpnameConcurrencyAndClaimStateMachine(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	sess, tok, err := s.CreateOpnameSession(ctx, storage.CreateOpnameSessionInput{
		AccountID:     1,
		DatabaseID:    3180031,
		AccountName:   "Test",
		DatabaseAlias: "Demo CIM",
		WarehouseID:   100,
		WarehouseName: "Gudang Simulasi",
		BlindMode:     true,
		TransDate:     "2026-12-05",
		CreatedBy:     "counter@example.com",
	})
	if err != nil {
		t.Fatalf("CreateOpnameSession: %v", err)
	}

	// 1. Bind Perintah Stok Opname after blank session start
	sess, err = s.BindOpnameOrder(ctx, sess.ID, tok, 53, "OPO.00004", "2026-12-05", []storage.OpnameLineSeed{
		{
			OrderDetailID:  1,
			AccurateItemID: 200,
			ItemNo:         "SIM-STD-MU",
			ItemName:       "Multi Unit",
			UnitID:         50,
			UnitName:       "PCS",
			UnitRatio:      1,
			BookQty:        30,
			StockFetched:   true,
		},
	})
	if err != nil || sess.OpnameOrderID != 53 || sess.OpnameOrderNumber != "OPO.00004" {
		t.Fatalf("BindOpnameOrder failed: err=%v sess=%+v", err, sess)
	}

	// 2. Fire 10 parallel ScanOpnameItem calls and verify zero lost updates + 10 audit events
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, scanErr := s.ScanOpnameItem(ctx, sess.ID, tok, storage.OpnameLineSeed{
				AccurateItemID: 200,
				ItemNo:         "SIM-STD-MU",
				ItemName:       "Multi Unit",
				UnitID:         50,
				UnitName:       "PCS",
				UnitRatio:      1,
				Actor:          "counter@example.com",
				ScannedCode:    "SIM-STD-MU",
			}, 1)
			if scanErr != nil {
				errs <- scanErr
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for scanErr := range errs {
		t.Fatalf("concurrent ScanOpnameItem failed: %v", scanErr)
	}

	loaded, err := s.GetOpnameSession(ctx, sess.ID, tok)
	if err != nil || len(loaded.Lines) != 1 || loaded.Lines[0].CountedQty != 10 {
		t.Fatalf("expected exact counted_qty=10 after 10 concurrent scans, got %+v err=%v", loaded.Lines, err)
	}
	events, err := s.ListOpnameScanEvents(ctx, sess.ID, 50)
	if err != nil || len(events) != 10 {
		t.Fatalf("expected 10 scan events, got %d err=%v", len(events), err)
	}

	// 3. Review -> Claim -> Warning revert -> Reclaim -> Submit Unknown -> Stale Recover -> Submitted
	reviewed, err := s.ReviewOpnameSession(ctx, sess.ID, loaded.Revision, 91, "2026-12-05", "done", "sup@example.com")
	if err != nil || reviewed.SubmitStatus != model.OpnameSubmitReviewed || reviewed.Status != model.OpnameStatusCompleted {
		t.Fatalf("ReviewOpnameSession failed: err=%v sess=%+v", err, reviewed)
	}
	claimed1, err := s.ClaimOpnameSubmission(ctx, sess.ID, reviewed.Revision, 91, "sup@example.com", time.Now())
	if err != nil || claimed1.SubmitStatus != model.OpnameSubmitSubmitting || claimed1.UniqueDataNumber <= 0 {
		t.Fatalf("ClaimOpnameSubmission failed: err=%v sess=%+v", err, claimed1)
	}
	if _, err := s.ClaimOpnameSubmission(ctx, sess.ID, reviewed.Revision, 91, "sup@example.com", time.Now()); !errors.Is(err, storage.ErrOpnameConflict) {
		t.Fatalf("expected ErrOpnameConflict on duplicate claim, got %v", err)
	}
	warned, err := s.FinishOpnameSubmission(ctx, sess.ID, claimed1.Revision, model.OpnameSubmitSubmitting, model.OpnameSubmitReviewed, 0, "", "w_warning")
	if err != nil || warned.SubmitStatus != model.OpnameSubmitReviewed {
		t.Fatalf("expected revert to reviewed on warning, got %+v err=%v", warned, err)
	}

	staleStart := time.Now().Add(-180 * time.Second)
	claimed2, err := s.ClaimOpnameSubmission(ctx, sess.ID, warned.Revision, 91, "sup@example.com", staleStart)
	if err != nil || claimed2.UniqueDataNumber <= claimed1.UniqueDataNumber {
		t.Fatalf("expected monotonic unique_data_number on second claim, got %d <= %d err=%v", claimed2.UniqueDataNumber, claimed1.UniqueDataNumber, err)
	}
	unknown, err := s.RecoverStaleOpnameClaim(ctx, sess.ID, claimed2.Revision, time.Now())
	if err != nil || unknown.SubmitStatus != model.OpnameSubmitUnknown {
		t.Fatalf("RecoverStaleOpnameClaim failed: err=%v sess=%+v", err, unknown)
	}
	submitted, err := s.FinishOpnameSubmission(ctx, sess.ID, unknown.Revision, model.OpnameSubmitUnknown, model.OpnameSubmitSubmitted, 150, "OPR.00004", "")
	if err != nil || submitted.SubmitStatus != model.OpnameSubmitSubmitted || submitted.AccurateResultNumber != "OPR.00004" {
		t.Fatalf("FinishOpnameSubmission submitted failed: err=%v sess=%+v", err, submitted)
	}
}
