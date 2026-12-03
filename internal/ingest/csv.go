package ingest

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Oskarovsky/radarowiec/internal/db"
)

// ParsePurchaseCSV expects headers:
// supplier_nip,supplier_name,invoice_number,issue_date,name,unit,ean,qty,unit_price,net_amount
func ParsePurchaseCSV(r io.Reader) ([]db.LineIn, error) {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true
	cr.ReuseRecord = true
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	need := []string{"supplier_nip", "supplier_name", "invoice_number", "issue_date", "name", "unit", "qty", "unit_price"}
	for _, k := range need {
		if _, ok := idx[k]; !ok {
			return nil, fmt.Errorf("brak kolumny %s", k)
		}
	}
	var out []db.LineIn
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		get := func(k string) string {
			i, ok := idx[k]
			if !ok || i >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[i])
		}
		qty, err := strconv.ParseFloat(strings.ReplaceAll(get("qty"), ",", "."), 64)
		if err != nil {
			return nil, fmt.Errorf("qty: %w", err)
		}
		price, err := strconv.ParseFloat(strings.ReplaceAll(get("unit_price"), ",", "."), 64)
		if err != nil {
			return nil, fmt.Errorf("unit_price: %w", err)
		}
		netStr := get("net_amount")
		net := qty * price
		if netStr != "" {
			if n, err := strconv.ParseFloat(strings.ReplaceAll(netStr, ",", "."), 64); err == nil {
				net = n
			}
		}
		unit := get("unit")
		if unit == "" {
			unit = "szt"
		}
		out = append(out, db.LineIn{
			SupplierNIP:  get("supplier_nip"),
			SupplierName: get("supplier_name"),
			InvoiceNo:    get("invoice_number"),
			IssueDate:    get("issue_date"),
			Name:         get("name"),
			Unit:         unit,
			EAN:          get("ean"),
			Qty:          qty,
			UnitPrice:    price,
			NetAmount:    net,
			Source:       "csv",
		})
	}
	return out, nil
}
