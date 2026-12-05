package storage_test

import (
	"context"
	"errors"
	"testing"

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
