package db

import (
	"fmt"
	"time"
)

// SeedDemoInvoices builds ~90 days of purchase history with intentional price drifts.
func SeedDemoInvoices(d *DB, companyID int64) error {
	type item struct {
		Name string
		Unit string
		EAN  string
		Base float64
	}
	type vendor struct {
		NIP  string
		Name string
		Items []item
		BumpDay int // day offset when price jumps
		BumpPct float64
	}

	vendors := []vendor{
		{
			NIP: "5210001111", Name: "Młyn Polska Sp. z o.o.",
			BumpDay: 70, BumpPct: 0.12,
			Items: []item{
				{"Mąka tortowa typ 450 25kg", "worek", "5901234000011", 62.40},
				{"Cukier kryształ 1kg", "szt", "5901234000028", 3.85},
			},
		},
		{
			NIP: "6340002222", Name: "Oleje Śląsk SA",
			BumpDay: 75, BumpPct: 0.09,
			Items: []item{
				{"Olej rzepakowy 10L", "szt", "5901234000035", 78.00},
				{"Oliwa extra virgin 1L", "szt", "", 24.50},
			},
		},
		{
			NIP: "1130003333", Name: "Opakowania Nord Sp.j.",
			BumpDay: 80, BumpPct: 0.18,
			Items: []item{
				{"Karton fasonowy 40x30x20", "szt", "5901234000042", 2.15},
				{"Taśma pakowa 48mm", "rolka", "", 6.40},
			},
		},
		{
			NIP: "7770004444", Name: "Chemia Profi",
			BumpDay: 85, BumpPct: 0.07,
			Items: []item{
				{"Płyn do mycia 5L", "szt", "5901234000059", 31.20},
				{"Ręczniki papierowe 6 rolek", "opak", "", 18.90},
			},
		},
	}

	start := time.Now().AddDate(0, 0, -95).Truncate(24 * time.Hour)
	var lines []LineIn
	for _, v := range vendors {
		for day := 0; day <= 95; day += 7 {
			dt := start.AddDate(0, 0, day)
			date := dt.Format("2006-01-02")
			invNo := fmt.Sprintf("FV/%s/%d", dt.Format("2006"), 1000+day)
			factor := 1.0
			if day >= v.BumpDay {
				factor = 1 + v.BumpPct
			}
			// tiny noise before bump
			noise := 1.0 + float64((day%5)-2)*0.002
			for _, it := range v.Items {
				price := it.Base * noise
				if day >= v.BumpDay {
					price = it.Base * factor
				}
				qty := 10.0
				lines = append(lines, LineIn{
					SupplierNIP:  v.NIP,
					SupplierName: v.Name,
					InvoiceNo:    invNo,
					IssueDate:    date,
					Name:         it.Name,
					Unit:         it.Unit,
					EAN:          it.EAN,
					Qty:          qty,
					UnitPrice:    round2(price),
					NetAmount:    round2(price * qty),
					Source:       "demo",
				})
			}
		}
	}
	_, err := d.IngestLines(companyID, lines)
	if err != nil {
		return err
	}
	d.Audit(companyID, "system", "seed_demo", fmt.Sprintf("%d lines", len(lines)))
	return nil
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
