package adapter

import (
	"context"
	"fmt"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
)

// AsOpnameProvider extracts the provider-agnostic OpnameProvider capability from any accurate.Provider.
func AsOpnameProvider(p accurate.Provider) (accurate.OpnameProvider, error) {
	if p == nil {
		return nil, fmt.Errorf("accurate provider is nil")
	}
	op, ok := p.(accurate.OpnameProvider)
	if !ok {
		return nil, fmt.Errorf("provider %s does not support Stock Opname operations", p.ID())
	}
	return op, nil
}

// ListWarehouses lists active warehouses via the provider-agnostic OpnameProvider interface.
func ListWarehouses(ctx context.Context, p accurate.Provider, query string, page, pageSize int) ([]accurate.Warehouse, accurate.Pagination, error) {
	op, err := AsOpnameProvider(p)
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	return op.ListWarehouses(ctx, query, page, pageSize)
}

// GetStockOpnameOrderDetail loads Perintah Stok Opname header, warehouse, and un-clamped book stock lines.
func GetStockOpnameOrderDetail(ctx context.Context, p accurate.Provider, orderID int64) (accurate.StockOpnameOrderDetail, error) {
	op, err := AsOpnameProvider(p)
	if err != nil {
		return accurate.StockOpnameOrderDetail{}, err
	}
	return op.GetStockOpnameOrderDetail(ctx, orderID)
}

// GetItemWarehouseDetail fetches warehouse-specific stock, configured units, and SN/Batch flags for an item.
func GetItemWarehouseDetail(ctx context.Context, p accurate.Provider, itemID, warehouseID int64, warehouseName string) (accurate.OpnameItemDetail, error) {
	op, err := AsOpnameProvider(p)
	if err != nil {
		return accurate.OpnameItemDetail{}, err
	}
	return op.GetItemWarehouseDetail(ctx, itemID, warehouseID, warehouseName)
}

// ListItemMasterMetadata fetches items with unit options and SN/Batch flags for autocomplete and bulk enrichment.
func ListItemMasterMetadata(ctx context.Context, p accurate.Provider, query string, page, pageSize int) ([]accurate.OpnameItemDetail, accurate.Pagination, error) {
	op, err := AsOpnameProvider(p)
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	return op.ListItemMasterMetadata(ctx, query, page, pageSize)
}

// ListItemWarehouseSerials lists remaining serial/batch numbers for an item in a warehouse.
func ListItemWarehouseSerials(ctx context.Context, p accurate.Provider, itemID, warehouseID int64) ([]accurate.ItemWarehouseSerial, error) {
	op, err := AsOpnameProvider(p)
	if err != nil {
		return nil, err
	}
	return op.ListItemWarehouseSerials(ctx, itemID, warehouseID)
}

// AsOpnameSubmitProvider extracts the OpnameSubmitProvider capability from any accurate.Provider.
func AsOpnameSubmitProvider(p accurate.Provider) (accurate.OpnameSubmitProvider, error) {
	if p == nil {
		return nil, fmt.Errorf("accurate provider is nil")
	}
	sp, ok := p.(accurate.OpnameSubmitProvider)
	if !ok {
		return nil, fmt.Errorf("provider %s does not support Stock Opname direct submission", p.ID())
	}
	return sp, nil
}

// ListStockOpnameResultNumbering lists OPR automatic numbering sequences.
func ListStockOpnameResultNumbering(ctx context.Context, p accurate.Provider) ([]accurate.OpnameResultAutoNumber, error) {
	sp, err := AsOpnameSubmitProvider(p)
	if err != nil {
		return nil, err
	}
	return sp.ListStockOpnameResultNumbering(ctx)
}

// SaveStockOpnameResult submits a Stock Opname Result to Accurate.
func SaveStockOpnameResult(ctx context.Context, p accurate.Provider, input accurate.OpnameResultSaveInput) (accurate.OpnameResultSaveOutput, error) {
	sp, err := AsOpnameSubmitProvider(p)
	if err != nil {
		return accurate.OpnameResultSaveOutput{}, err
	}
	return sp.SaveStockOpnameResult(ctx, input)
}

// FindStockOpnameResultByMarker searches Accurate Stock Opname Results for the reconciliation marker.
func FindStockOpnameResultByMarker(ctx context.Context, p accurate.Provider, marker string) (*accurate.OpnameResultIdentity, error) {
	sp, err := AsOpnameSubmitProvider(p)
	if err != nil {
		return nil, err
	}
	return sp.FindStockOpnameResultByMarker(ctx, marker)
}
