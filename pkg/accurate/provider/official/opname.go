package official

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
)

func (p *Provider) sessionCredentials() (host, sessionID string, err error) {
	p.mu.RLock()
	host = p.host
	sessionID = p.sessionID
	p.mu.RUnlock()
	if host == "" {
		return "", "", accurate.ErrSessionExpired
	}
	return host, sessionID, nil
}

func (p *Provider) ListWarehouses(ctx context.Context, query string, page, pageSize int) ([]accurate.Warehouse, accurate.Pagination, error) {
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	q := url.Values{
		"fields":           {"id,name,defaultWarehouse,scrapWarehouse,suspended"},
		"filter.suspended": {"false"},
		"sp.page":          {strconv.Itoa(page)},
		"sp.pageSize":      {strconv.Itoa(pageSize)},
	}
	if strings.TrimSpace(query) != "" {
		q.Set("keywords", strings.TrimSpace(query))
	}
	body, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/warehouse/list.do", q, sessionID)
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	var raw struct {
		S        bool                `json:"s"`
		Sp       accurate.Pagination `json:"sp"`
		ErrorMsg string              `json:"errorMsg"`
		D        []struct {
			ID               int64  `json:"id"`
			Name             string `json:"name"`
			DefaultWarehouse bool   `json:"defaultWarehouse"`
			ScrapWarehouse   bool   `json:"scrapWarehouse"`
			Suspended        bool   `json:"suspended"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, accurate.Pagination{}, p.sanitizeError(fmt.Errorf("failed to decode warehouse list: %w", err))
	}
	if !raw.S {
		msg := raw.ErrorMsg
		if msg == "" {
			msg = "warehouse list returned unsuccessful response"
		}
		if strings.Contains(strings.ToLower(msg), "session") || strings.Contains(strings.ToLower(msg), "token") {
			return nil, accurate.Pagination{}, fmt.Errorf("%w: %s", accurate.ErrSessionExpired, msg)
		}
		return nil, accurate.Pagination{}, p.sanitizeError(errors.New(msg))
	}
	items := make([]accurate.Warehouse, 0, len(raw.D))
	for _, w := range raw.D {
		if w.ID <= 0 || w.Suspended {
			continue
		}
		items = append(items, accurate.Warehouse{
			ID:               w.ID,
			Name:             w.Name,
			DefaultWarehouse: w.DefaultWarehouse,
			ScrapWarehouse:   w.ScrapWarehouse,
			Suspended:        w.Suspended,
		})
	}
	return items, raw.Sp, nil
}

func (p *Provider) GetStockOpnameOrderDetail(ctx context.Context, orderID int64) (accurate.StockOpnameOrderDetail, error) {
	ok, reason := p.SupportsSource(string(accurate.SourceStockOpnameOrder))
	if !ok {
		return accurate.StockOpnameOrderDetail{}, fmt.Errorf("source %s unavailable: %s", accurate.SourceStockOpnameOrder, reason)
	}
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return accurate.StockOpnameOrderDetail{}, err
	}
	if orderID <= 0 {
		return accurate.StockOpnameOrderDetail{}, fmt.Errorf("orderID must be positive")
	}
	body, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/stock-opname-order/detail.do", url.Values{"id": {strconv.FormatInt(orderID, 10)}}, sessionID)
	if err != nil {
		return accurate.StockOpnameOrderDetail{}, err
	}
	var raw struct {
		S        bool   `json:"s"`
		ErrorMsg string `json:"errorMsg"`
		D        struct {
			ID          int64  `json:"id"`
			Number      string `json:"number"`
			TransDate   string `json:"transDate"`
			Status      string `json:"status"`
			StatusName  string `json:"statusName"`
			WarehouseID int64  `json:"warehouseId"`
			Warehouse   struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"warehouse"`
			DetailItem []struct {
				ID             int64               `json:"id"`
				ItemID         int64               `json:"itemId"`
				Quantity       accurate.FlexFloat  `json:"quantity"`
				BookQuantity   accurate.FlexFloat  `json:"bookQuantity"`
				QuantityResult *accurate.FlexFloat `json:"quantityResult"`
				HasOpname      bool                `json:"hasOpname"`
				ItemUnitID     int64               `json:"itemUnitId"`
				UnitRatio      accurate.FlexFloat  `json:"unitRatio"`
				Item           struct {
					ID               int64   `json:"id"`
					No               string  `json:"no"`
					Name             string  `json:"name"`
					UPCNo            *string `json:"upcNo"`
					SerialNumberType string  `json:"serialNumberType"`
				} `json:"item"`
				ItemUnit struct {
					ID   int64  `json:"id"`
					Name string `json:"name"`
				} `json:"itemUnit"`
			} `json:"detailItem"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return accurate.StockOpnameOrderDetail{}, p.sanitizeError(fmt.Errorf("failed to decode stock opname order detail: %w", err))
	}
	if !raw.S {
		msg := raw.ErrorMsg
		if msg == "" {
			msg = "stock opname order detail returned unsuccessful response"
		}
		if strings.Contains(strings.ToLower(msg), "session") || strings.Contains(strings.ToLower(msg), "token") {
			return accurate.StockOpnameOrderDetail{}, fmt.Errorf("%w: %s", accurate.ErrSessionExpired, msg)
		}
		return accurate.StockOpnameOrderDetail{}, p.sanitizeError(errors.New(msg))
	}
	whID := raw.D.WarehouseID
	if whID == 0 {
		whID = raw.D.Warehouse.ID
	}
	lines := make([]accurate.StockOpnameOrderLine, 0, len(raw.D.DetailItem))
	for _, it := range raw.D.DetailItem {
		itemID := it.ItemID
		if itemID == 0 {
			itemID = it.Item.ID
		}
		unitID := it.ItemUnitID
		if unitID == 0 {
			unitID = it.ItemUnit.ID
		}
		unitName := strings.TrimSpace(it.ItemUnit.Name)
		if unitName == "" {
			unitName = "PCS"
		}
		ratio := it.UnitRatio.Float64()
		if ratio <= 0 {
			ratio = 1
		}
		bookQty := it.Quantity.Float64()
		if bookQty == 0 && it.BookQuantity.Float64() != 0 {
			bookQty = it.BookQuantity.Float64()
		}
		upc := ""
		if it.Item.UPCNo != nil {
			upc = strings.TrimSpace(*it.Item.UPCNo)
		}
		var qtyRes *float64
		if it.QuantityResult != nil {
			v := it.QuantityResult.Float64()
			qtyRes = &v
		}
		lines = append(lines, accurate.StockOpnameOrderLine{
			OrderDetailID:    it.ID,
			AccurateItemID:   itemID,
			ItemNo:           strings.TrimSpace(it.Item.No),
			ItemName:         strings.TrimSpace(it.Item.Name),
			UPCNo:            accurate.ResolveBarcode(upc, it.Item.No),
			UnitID:           unitID,
			UnitName:         unitName,
			UnitRatio:        ratio,
			BookQty:          bookQty,
			QuantityResult:   qtyRes,
			HasOpname:        it.HasOpname,
			SerialNumberType: strings.TrimSpace(it.Item.SerialNumberType),
			Units:            []accurate.ItemUnitOption{{UnitID: unitID, UnitName: unitName, Ratio: ratio}},
		})
	}
	return accurate.StockOpnameOrderDetail{
		ID:            raw.D.ID,
		Number:        raw.D.Number,
		TransDate:     raw.D.TransDate,
		Status:        raw.D.Status,
		StatusName:    raw.D.StatusName,
		WarehouseID:   whID,
		WarehouseName: raw.D.Warehouse.Name,
		Lines:         lines,
	}, nil
}

func officialUnitOptions(ids [5]*int64, names [5]string, ratios [5]float64) []accurate.ItemUnitOption {
	opts := make([]accurate.ItemUnitOption, 0, 5)
	seen := make(map[string]struct{})
	for i := 0; i < 5; i++ {
		name := strings.TrimSpace(names[i])
		if name == "" {
			continue
		}
		key := strings.ToUpper(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		uid := int64(0)
		if ids[i] != nil {
			uid = *ids[i]
		}
		r := ratios[i]
		if i == 0 || r <= 0 {
			r = 1
		}
		opts = append(opts, accurate.ItemUnitOption{UnitID: uid, UnitName: name, Ratio: r})
	}
	return opts
}

func (p *Provider) GetItemWarehouseDetail(ctx context.Context, itemID int64, warehouseID int64, warehouseName string) (accurate.OpnameItemDetail, error) {
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return accurate.OpnameItemDetail{}, err
	}
	if itemID <= 0 {
		return accurate.OpnameItemDetail{}, fmt.Errorf("itemID must be positive")
	}
	body, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/item/detail.do", url.Values{"id": {strconv.FormatInt(itemID, 10)}}, sessionID)
	if err != nil {
		return accurate.OpnameItemDetail{}, err
	}
	var raw struct {
		S        bool   `json:"s"`
		ErrorMsg string `json:"errorMsg"`
		D        struct {
			ID               int64              `json:"id"`
			No               string             `json:"no"`
			Name             string             `json:"name"`
			UPCNo            *string            `json:"upcNo"`
			ManageSN         bool               `json:"manageSN"`
			ForceSN          bool               `json:"forceSN"`
			ManageExpired    bool               `json:"manageExpired"`
			SerialNumberType string             `json:"serialNumberType"`
			Unit1ID          *int64             `json:"unit1Id"`
			Unit1Name        string             `json:"unit1Name"`
			Unit1            *struct{ Name string `json:"name"` } `json:"unit1"`
			Unit2ID          *int64             `json:"unit2Id"`
			Unit2Name        string             `json:"unit2Name"`
			Unit2            *struct{ Name string `json:"name"` } `json:"unit2"`
			Ratio2           accurate.FlexFloat `json:"ratio2"`
			Unit3ID          *int64             `json:"unit3Id"`
			Unit3Name        string             `json:"unit3Name"`
			Unit3            *struct{ Name string `json:"name"` } `json:"unit3"`
			Ratio3           accurate.FlexFloat `json:"ratio3"`
			Unit4ID          *int64             `json:"unit4Id"`
			Unit4Name        string             `json:"unit4Name"`
			Unit4            *struct{ Name string `json:"name"` } `json:"unit4"`
			Ratio4           accurate.FlexFloat `json:"ratio4"`
			Unit5ID          *int64             `json:"unit5Id"`
			Unit5Name        string             `json:"unit5Name"`
			Unit5            *struct{ Name string `json:"name"` } `json:"unit5"`
			Ratio5           accurate.FlexFloat `json:"ratio5"`
			DetailWarehouse  []struct {
				ID            int64              `json:"id"`
				Name          string             `json:"name"`
				WarehouseName string             `json:"warehouseName"`
				Balance       accurate.FlexFloat `json:"balance"`
				Unit1Quantity accurate.FlexFloat `json:"unit1Quantity"`
			} `json:"detailWarehouseData"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return accurate.OpnameItemDetail{}, p.sanitizeError(fmt.Errorf("failed to decode item detail: %w", err))
	}
	if !raw.S {
		msg := raw.ErrorMsg
		if msg == "" {
			msg = "item detail returned unsuccessful response"
		}
		if strings.Contains(strings.ToLower(msg), "session") || strings.Contains(strings.ToLower(msg), "token") {
			return accurate.OpnameItemDetail{}, fmt.Errorf("%w: %s", accurate.ErrSessionExpired, msg)
		}
		return accurate.OpnameItemDetail{}, p.sanitizeError(errors.New(msg))
	}

	uName := func(flat string, nested *struct{ Name string `json:"name"` }) string {
		if strings.TrimSpace(flat) != "" {
			return strings.TrimSpace(flat)
		}
		if nested != nil {
			return strings.TrimSpace(nested.Name)
		}
		return ""
	}
	units := officialUnitOptions(
		[5]*int64{raw.D.Unit1ID, raw.D.Unit2ID, raw.D.Unit3ID, raw.D.Unit4ID, raw.D.Unit5ID},
		[5]string{
			uName(raw.D.Unit1Name, raw.D.Unit1),
			uName(raw.D.Unit2Name, raw.D.Unit2),
			uName(raw.D.Unit3Name, raw.D.Unit3),
			uName(raw.D.Unit4Name, raw.D.Unit4),
			uName(raw.D.Unit5Name, raw.D.Unit5),
		},
		[5]float64{1, raw.D.Ratio2.Float64(), raw.D.Ratio3.Float64(), raw.D.Ratio4.Float64(), raw.D.Ratio5.Float64()},
	)

	whStock := 0.0
	matchedWh := false
	resolvedWhName := warehouseName
	for _, wh := range raw.D.DetailWarehouse {
		if (warehouseID > 0 && wh.ID == warehouseID) || (warehouseID == 0 && warehouseName != "" && (strings.EqualFold(wh.Name, warehouseName) || strings.EqualFold(wh.WarehouseName, warehouseName))) {
			matchedWh = true
			whStock = wh.Unit1Quantity.Float64()
			if whStock == 0 && wh.Balance.Float64() != 0 {
				whStock = wh.Balance.Float64()
			}
			if wh.Name != "" {
				resolvedWhName = wh.Name
			} else if wh.WarehouseName != "" {
				resolvedWhName = wh.WarehouseName
			}
			break
		}
	}

	// Fallback to /api/item/get-stock.do when detailWarehouseData is absent in Official item/detail.do
	if !matchedWh && warehouseName != "" && raw.D.No != "" {
		sq := url.Values{"no": {raw.D.No}, "warehouseName": {warehouseName}}
		if sb, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/item/get-stock.do", sq, sessionID); err == nil {
			var sraw struct {
				S bool `json:"s"`
				D struct {
					AvailableStock accurate.FlexFloat `json:"availableStock"`
					Balance        accurate.FlexFloat `json:"balance"`
					Stock          accurate.FlexFloat `json:"stock"`
				} `json:"d"`
			}
			if json.Unmarshal(sb, &sraw) == nil && sraw.S {
				if sraw.D.Balance.Float64() != 0 {
					whStock = sraw.D.Balance.Float64()
				} else if sraw.D.AvailableStock.Float64() != 0 {
					whStock = sraw.D.AvailableStock.Float64()
				} else {
					whStock = sraw.D.Stock.Float64()
				}
			}
		}
	}

	upc := ""
	if raw.D.UPCNo != nil {
		upc = strings.TrimSpace(*raw.D.UPCNo)
	}
	return accurate.OpnameItemDetail{
		ID:               raw.D.ID,
		No:               strings.TrimSpace(raw.D.No),
		Name:             strings.TrimSpace(raw.D.Name),
		UPCNo:            accurate.ResolveBarcode(upc, raw.D.No),
		WarehouseID:      warehouseID,
		WarehouseName:    resolvedWhName,
		WarehouseStock:   whStock,
		Units:            units,
		ManageSN:         raw.D.ManageSN,
		ForceSN:          raw.D.ForceSN,
		ManageExpired:    raw.D.ManageExpired,
		SerialNumberType: accurate.NormalizeSerialNumberType(raw.D.ManageSN, raw.D.SerialNumberType),
	}, nil
}

func (p *Provider) ListItemMasterMetadata(ctx context.Context, query string, page, pageSize int) ([]accurate.OpnameItemDetail, accurate.Pagination, error) {
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	q := url.Values{
		"fields":          {"id,no,name,upcNo,unit1Id,unit1Name,unit2Id,unit2Name,ratio2,unit3Id,unit3Name,ratio3,unit4Id,unit4Name,ratio4,unit5Id,unit5Name,ratio5,manageSN,forceSN,manageExpired,serialNumberType"},
		"filter.itemType": {string(accurate.InventoryItemType)},
		"sp.page":         {strconv.Itoa(page)},
		"sp.pageSize":     {strconv.Itoa(pageSize)},
	}
	if strings.TrimSpace(query) != "" {
		q.Set("keywords", strings.TrimSpace(query))
	}
	body, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/item/list.do", q, sessionID)
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	var raw struct {
		S        bool                `json:"s"`
		Sp       accurate.Pagination `json:"sp"`
		ErrorMsg string              `json:"errorMsg"`
		D        []struct {
			ID               int64              `json:"id"`
			No               string             `json:"no"`
			Name             string             `json:"name"`
			UPCNo            *string            `json:"upcNo"`
			Unit1ID          *int64             `json:"unit1Id"`
			Unit1Name        *string            `json:"unit1Name"`
			Unit2ID          *int64             `json:"unit2Id"`
			Unit2Name        *string            `json:"unit2Name"`
			Ratio2           accurate.FlexFloat `json:"ratio2"`
			Unit3ID          *int64             `json:"unit3Id"`
			Unit3Name        *string            `json:"unit3Name"`
			Ratio3           accurate.FlexFloat `json:"ratio3"`
			Unit4ID          *int64             `json:"unit4Id"`
			Unit4Name        *string            `json:"unit4Name"`
			Ratio4           accurate.FlexFloat `json:"ratio4"`
			Unit5ID          *int64             `json:"unit5Id"`
			Unit5Name        *string            `json:"unit5Name"`
			Ratio5           accurate.FlexFloat `json:"ratio5"`
			ManageSN         bool               `json:"manageSN"`
			ForceSN          bool               `json:"forceSN"`
			ManageExpired    bool               `json:"manageExpired"`
			SerialNumberType string             `json:"serialNumberType"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, accurate.Pagination{}, p.sanitizeError(fmt.Errorf("failed to decode item metadata list: %w", err))
	}
	if !raw.S {
		msg := raw.ErrorMsg
		if msg == "" {
			msg = "item metadata list returned unsuccessful response"
		}
		if strings.Contains(strings.ToLower(msg), "session") || strings.Contains(strings.ToLower(msg), "token") {
			return nil, accurate.Pagination{}, fmt.Errorf("%w: %s", accurate.ErrSessionExpired, msg)
		}
		return nil, accurate.Pagination{}, p.sanitizeError(errors.New(msg))
	}
	strOrEmpty := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	items := make([]accurate.OpnameItemDetail, 0, len(raw.D))
	for _, it := range raw.D {
		upc := strOrEmpty(it.UPCNo)
		items = append(items, accurate.OpnameItemDetail{
			ID:   it.ID,
			No:   strings.TrimSpace(it.No),
			Name: strings.TrimSpace(it.Name),
			UPCNo: accurate.ResolveBarcode(upc, it.No),
			Units: officialUnitOptions(
				[5]*int64{it.Unit1ID, it.Unit2ID, it.Unit3ID, it.Unit4ID, it.Unit5ID},
				[5]string{strOrEmpty(it.Unit1Name), strOrEmpty(it.Unit2Name), strOrEmpty(it.Unit3Name), strOrEmpty(it.Unit4Name), strOrEmpty(it.Unit5Name)},
				[5]float64{1, it.Ratio2.Float64(), it.Ratio3.Float64(), it.Ratio4.Float64(), it.Ratio5.Float64()},
			),
			ManageSN:         it.ManageSN,
			ForceSN:          it.ForceSN,
			ManageExpired:    it.ManageExpired,
			SerialNumberType: accurate.NormalizeSerialNumberType(it.ManageSN, it.SerialNumberType),
		})
	}
	return items, raw.Sp, nil
}

func (p *Provider) ListItemWarehouseSerials(ctx context.Context, itemID, warehouseID int64) ([]accurate.ItemWarehouseSerial, error) {
	return []accurate.ItemWarehouseSerial{}, nil
}

func (p *Provider) executeJSONPost(ctx context.Context, fullURL string, payload any, sessionID string) ([]byte, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, p.sanitizeError(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(encoded))
	if err != nil {
		return nil, p.sanitizeError(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	if sessionID != "" {
		req.Header.Set("X-Session-ID", sessionID)
	}
	if p.signatureSecret != "" {
		timestamp := p.now().UTC().Format(p.timestampFormat)
		req.Header.Set("X-Api-Timestamp", timestamp)
		req.Header.Set("X-Api-Signature", GenerateSignature(timestamp, p.signatureSecret))
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, p.sanitizeError(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, p.sanitizeError(err)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w: status %d unauthorized", accurate.ErrSessionExpired, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, p.sanitizeError(fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body)))
	}
	return body, nil
}

func normalizeOfficialDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		return s[8:10] + "/" + s[5:7] + "/" + s[0:4]
	}
	return s
}

func (p *Provider) ListStockOpnameResultNumbering(ctx context.Context) ([]accurate.OpnameResultAutoNumber, error) {
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"fields":                      {"id,name,transactionType,suspended"},
		"filter.transactionType.op":   {"EQUAL"},
		"filter.transactionType.val":  {"OPR"},
		"sp.page":                     {"1"},
		"sp.pageSize":                 {"50"},
	}
	body, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/auto-number/list.do", q, sessionID)
	if err != nil {
		return nil, err
	}
	var raw struct {
		S        bool   `json:"s"`
		ErrorMsg string `json:"errorMsg"`
		D        []struct {
			ID              int64  `json:"id"`
			Name            string `json:"name"`
			TransactionType string `json:"transactionType"`
			Suspended       bool   `json:"suspended"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, p.sanitizeError(fmt.Errorf("failed to decode auto-number list: %w", err))
	}
	if !raw.S {
		if raw.ErrorMsg != "" {
			return nil, p.sanitizeError(errors.New(raw.ErrorMsg))
		}
		return nil, errors.New("auto-number list returned unsuccessful response")
	}
	out := make([]accurate.OpnameResultAutoNumber, 0, len(raw.D))
	for _, item := range raw.D {
		if item.ID <= 0 || item.Suspended {
			continue
		}
		out = append(out, accurate.OpnameResultAutoNumber{ID: item.ID, Name: item.Name})
	}
	return out, nil
}

func (p *Provider) SaveStockOpnameResult(ctx context.Context, input accurate.OpnameResultSaveInput) (accurate.OpnameResultSaveOutput, error) {
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return accurate.OpnameResultSaveOutput{}, err
	}
	if strings.TrimSpace(input.OpnameOrderNumber) == "" {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultRejected, Messages: []string{"Perintah Stok Opname number is required"}}, nil
	}
	if len(input.Lines) == 0 {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultRejected, Messages: []string{"At least one counted item is required"}}, nil
	}

	// Official OpenAPI /api/stock-opname-result/save.do accepts base-unit {itemNo, quantity} without detailSerialNumber.
	qtyByItemNo := make(map[string]float64)
	orderItemNos := make([]string, 0, len(input.Lines))
	for _, line := range input.Lines {
		if line.ManageSN && len(line.Serials) > 0 {
			return accurate.OpnameResultSaveOutput{
				State:    accurate.OpnameResultRejected,
				Messages: []string{fmt.Sprintf("Official Open API does not support submitting serial/batch numbers for %s; use Accurate Web account or Excel export", line.ItemNo)},
			}, nil
		}
		ratio := line.UnitRatio
		if ratio <= 0 {
			ratio = 1
		}
		if _, seen := qtyByItemNo[line.ItemNo]; !seen {
			orderItemNos = append(orderItemNos, line.ItemNo)
		}
		qtyByItemNo[line.ItemNo] += line.Quantity * ratio
	}

	type detailItem struct {
		ItemNo   string  `json:"itemNo"`
		Quantity float64 `json:"quantity"`
	}
	details := make([]detailItem, 0, len(orderItemNos))
	for _, itemNo := range orderItemNos {
		details = append(details, detailItem{ItemNo: itemNo, Quantity: qtyByItemNo[itemNo]})
	}

	payload := map[string]any{
		"orderNumber": input.OpnameOrderNumber,
		"transDate":   normalizeOfficialDate(input.TransDate),
		"description": input.Description,
		"detailItem":  details,
	}
	if input.TypeAutoNumber > 0 {
		payload["typeAutoNumber"] = input.TypeAutoNumber
	}

	body, err := p.executeJSONPost(ctx, host+"/accurate/api/stock-opname-result/save.do", payload, sessionID)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return accurate.OpnameResultSaveOutput{}, err
		}
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{err.Error()}}, nil
	}

	var resp struct {
		S bool            `json:"s"`
		D json.RawMessage `json:"d"`
		R struct {
			ID     int64  `json:"id"`
			Number string `json:"number"`
		} `json:"r"`
		ErrorMsg string `json:"errorMsg"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{"Unable to parse Official API response"}}, nil
	}
	if resp.S {
		if resp.R.ID <= 0 || strings.TrimSpace(resp.R.Number) == "" {
			return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{"Accurate returned success without document identity"}}, nil
		}
		return accurate.OpnameResultSaveOutput{
			State:  accurate.OpnameResultSaved,
			ID:     resp.R.ID,
			Number: resp.R.Number,
		}, nil
	}
	var msgs []string
	_ = json.Unmarshal(resp.D, &msgs)
	if len(msgs) == 0 && resp.ErrorMsg != "" {
		msgs = []string{resp.ErrorMsg}
	}
	if len(msgs) == 0 {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown}, nil
	}
	return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultRejected, Messages: msgs}, nil
}

func (p *Provider) FindStockOpnameResultByMarker(ctx context.Context, marker string) (*accurate.OpnameResultIdentity, error) {
	host, sessionID, err := p.sessionCredentials()
	if err != nil {
		return nil, err
	}
	marker = strings.TrimSpace(marker)
	if marker == "" {
		return nil, fmt.Errorf("marker is required")
	}
	q := url.Values{
		"fields":              {"id,number,description"},
		"filter.keywords.op":  {"CONTAIN"},
		"filter.keywords.val": {marker},
		"sp.page":             {"1"},
		"sp.pageSize":         {"20"},
	}
	body, err := p.executeRequest(ctx, http.MethodGet, host+"/accurate/api/stock-opname-result/list.do", q, sessionID)
	if err != nil {
		return nil, err
	}
	var raw struct {
		S        bool   `json:"s"`
		ErrorMsg string `json:"errorMsg"`
		D        []struct {
			ID          int64   `json:"id"`
			Number      string  `json:"number"`
			Description *string `json:"description"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, p.sanitizeError(fmt.Errorf("failed to decode stock-opname-result list: %w", err))
	}
	if !raw.S {
		if raw.ErrorMsg != "" {
			return nil, p.sanitizeError(errors.New(raw.ErrorMsg))
		}
		return nil, errors.New("stock-opname-result list returned unsuccessful response")
	}
	for _, row := range raw.D {
		desc := ""
		if row.Description != nil {
			desc = *row.Description
		}
		if row.ID > 0 && row.Number != "" && strings.Contains(desc, marker) {
			return &accurate.OpnameResultIdentity{
				ID:          row.ID,
				Number:      row.Number,
				Description: desc,
			}, nil
		}
	}
	return nil, nil
}
