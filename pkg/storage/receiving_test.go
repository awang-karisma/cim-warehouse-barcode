package storage_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
)

func receiptDraft() model.ReceivingDraftInput {
	expected := 18.0
	return model.ReceivingDraftInput{
		VendorID: 53, VendorNo: "V-53", SupplierName: "Supplier", WarehouseID: 50, WarehouseName: "Main", TypeAutoNumber: 69,
		SuratJalanNo: "SJ-FIXTURE-1", ReceiveDate: "2026-12-05", Notes: "delivery",
		Lines: []model.ReceivingLine{{AccurateItemID: 173, ItemNo: "pMp002", ItemName: "Sample item", UnitName: "PCS", ExpectedQty: &expected, CartonCount: 2, PieceCount: 3, ReceivedQty: 17.5, LabelCopies: 4}},
	}
}

func TestReceivingLogLifecyclePreservesOrderedCounts(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	created, err := s.CreateReceivingLog(ctx, 1, 881, "Test", "Fixture", "operator@example.test", receiptDraft())
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != model.ReceivingDraft || len(created.Lines) != 1 {
		t.Fatalf("created = %#v", created)
	}
	line := created.Lines[0]
	if line.CartonCount != 2 || line.PieceCount != 3 || line.ReceivedQty != 17.5 || line.LabelCopies != 4 {
		t.Fatalf("independent counts lost: %#v", line)
	}

	updated, err := s.UpdateReceivingLog(ctx, created.ID, created.Revision, receiptDraft())
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != created.Revision+1 || updated.Status != model.ReceivingDraft {
		t.Fatalf("updated = %#v", updated)
	}
	if _, err = s.UpdateReceivingLog(ctx, created.ID, created.Revision, receiptDraft()); !errors.Is(err, storage.ErrReceivingConflict) {
		t.Fatalf("stale update error = %v", err)
	}

	reviewed, err := s.ReviewReceivingLog(ctx, updated.ID, updated.Revision, "reviewer@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if reviewed.Status != model.ReceivingReviewed || reviewed.ReviewedBy != "reviewer@example.test" {
		t.Fatalf("reviewed = %#v", reviewed)
	}
	claimed, err := s.ClaimReceivingSubmission(ctx, reviewed.ID, reviewed.Revision, "submitter@example.test", time.UnixMilli(1764921600000))
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Status != model.ReceivingSubmitting || claimed.Revision != reviewed.Revision+1 {
		t.Fatalf("claimed = %#v", claimed)
	}
	var key int64
	if err = s.DB().QueryRowContext(ctx, `SELECT unique_data_number FROM receiving_logs WHERE id=?`, claimed.ID).Scan(&key); err != nil || key != 1764921600000 {
		t.Fatalf("claim key = %d, %v", key, err)
	}
	if err = s.SetReceivingJob(ctx, claimed.ID, claimed.Revision, "bg-job"); err != nil {
		t.Fatal(err)
	}
	submitted, err := s.FinishReceivingSubmission(ctx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitted, 55, "RI.TEST.0001", "")
	if err != nil {
		t.Fatal(err)
	}
	if submitted.Status != model.ReceivingSubmitted || submitted.AccurateReceiptID != 55 || submitted.AccurateReceiptNumber != "RI.TEST.0001" {
		t.Fatalf("submitted = %#v", submitted)
	}

	persisted, err := s.GetReceivingLog(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Status != model.ReceivingSubmitted || len(persisted.Lines) != 1 || persisted.Lines[0].ItemNo != "pMp002" {
		t.Fatalf("persisted = %#v", persisted)
	}
}

func TestReceivingStaleClaimNeverUnlocksForPost(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	created, err := s.CreateReceivingLog(ctx, 1, 881, "Test", "Fixture", "operator@example.test", receiptDraft())
	if err != nil {
		t.Fatal(err)
	}
	reviewed, err := s.ReviewReceivingLog(ctx, created.ID, created.Revision, "operator@example.test")
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimReceivingSubmission(ctx, reviewed.ID, reviewed.Revision, "operator@example.test", time.UnixMilli(1))
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := s.RecoverStaleReceivingClaim(ctx, claimed.ID, claimed.Revision, time.UnixMilli(120001))
	if err != nil {
		t.Fatal(err)
	}
	if unknown.Status != model.ReceivingSubmitUnknown {
		t.Fatalf("recovered = %#v", unknown)
	}
	if _, err = s.ClaimReceivingSubmission(ctx, unknown.ID, unknown.Revision, "operator@example.test", time.Now()); !errors.Is(err, storage.ErrReceivingConflict) {
		t.Fatalf("reclaimed unknown error = %v", err)
	}
}
