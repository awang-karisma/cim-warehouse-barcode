package storage_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
)

func TestItemBarcodesCRUDAndIsolation(t *testing.T) {
	ctx := context.Background()
	store, err := storage.New(storage.Options{SQLitePath: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	defer store.Close()

	// Create alias in DB 100
	created, err := store.UpsertItemBarcode(ctx, storage.CreateItemBarcodeInput{
		AccountID:      1,
		DatabaseID:     100,
		Barcode:        "18991234567890",
		AccurateItemID: 501,
		ItemNo:         "PMP002",
		ItemName:       "Pompa Air 2",
		UnitName:       "DUS",
		QtyPerScan:     24,
		IsCarton:       true,
		Notes:          "Master carton",
		CreatedBy:      "tester",
	})
	if err != nil {
		t.Fatalf("UpsertItemBarcode: %v", err)
	}
	if created.QtyPerScan != 24 || !created.IsCarton || created.UnitName != "DUS" {
		t.Fatalf("unexpected created alias: %+v", created)
	}

	// Database isolation: DB 200 must not see DB 100's barcode
	if _, err := store.FindItemBarcode(ctx, 1, 200, "18991234567890"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for different database, got %v", err)
	}

	// Exact lookup in DB 100
	found, err := store.FindItemBarcode(ctx, 1, 100, "18991234567890")
	if err != nil {
		t.Fatalf("FindItemBarcode: %v", err)
	}
	if found.ID != created.ID {
		t.Fatalf("expected ID %d, got %d", created.ID, found.ID)
	}

	// Upsert same (account_id, database_id, barcode) updates in place
	updated, err := store.UpsertItemBarcode(ctx, storage.CreateItemBarcodeInput{
		AccountID:      1,
		DatabaseID:     100,
		Barcode:        "18991234567890",
		AccurateItemID: 501,
		ItemNo:         "PMP002",
		ItemName:       "Pompa Air 2",
		UnitName:       "PACK",
		QtyPerScan:     6,
		IsCarton:       false,
		CreatedBy:      "tester",
	})
	if err != nil {
		t.Fatalf("UpsertItemBarcode update: %v", err)
	}
	if updated.ID != created.ID || updated.QtyPerScan != 6 || updated.UnitName != "PACK" {
		t.Fatalf("expected in-place update, got %+v", updated)
	}

	list, err := store.ListItemBarcodes(ctx, 1, 100, "PMP002")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListItemBarcodes: len=%d err=%v", len(list), err)
	}

	if err := store.DeleteItemBarcode(ctx, created.ID); err != nil {
		t.Fatalf("DeleteItemBarcode: %v", err)
	}
	if err := store.DeleteItemBarcode(ctx, created.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
