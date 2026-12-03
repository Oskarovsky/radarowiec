package db

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Oskarovsky/radarowiec/internal/engine"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaFS embed.FS

type DB struct {
	*sqlx.DB
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)", path)
	raw, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := raw.Ping(); err != nil {
		_ = raw.Close()
		return nil, err
	}
	schema, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(string(schema)); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	d := &DB{raw}
	if err := d.EnsureDemo(); err != nil {
		_ = raw.Close()
		return nil, err
	}
	return d, nil
}

type User struct {
	ID           int64  `db:"id"`
	CompanyID    int64  `db:"company_id"`
	Email        string `db:"email"`
	PasswordHash string `db:"password_hash"`
	Name         string `db:"name"`
}

type Company struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
	NIP  string `db:"nip"`
}

type AlertRule struct {
	CompanyID     int64   `db:"company_id"`
	PctThreshold  float64 `db:"pct_threshold"`
	AbsThreshold  float64 `db:"abs_threshold"`
	BaselineDays  int     `db:"baseline_days"`
	EmailDigest   int     `db:"email_digest"`
	WebhookURL    string  `db:"webhook_url"`
}

type AlertRow struct {
	ID             int64   `db:"id"`
	ProductName    string  `db:"product_name"`
	SupplierName   string  `db:"supplier_name"`
	ObservedPrice  float64 `db:"observed_price"`
	BaselinePrice  float64 `db:"baseline_price"`
	DeltaAbs       float64 `db:"delta_abs"`
	DeltaPct       float64 `db:"delta_pct"`
	Status         string  `db:"status"`
	CreatedAt      string  `db:"created_at"`
	InvoiceNumber  string  `db:"invoice_number"`
}

type SupplierInflation struct {
	SupplierName string  `db:"supplier_name"`
	AlertCount   int     `db:"alert_count"`
	AvgDeltaPct  float64 `db:"avg_delta_pct"`
	MaxDeltaPct  float64 `db:"max_delta_pct"`
}

type DashboardStats struct {
	OpenAlerts     int
	Suppliers      int
	Products       int
	Invoices       int
	AvgOpenDelta   float64
	RecentAlerts   []AlertRow
	TopInflation   []SupplierInflation
}

func (d *DB) EnsureDemo() error {
	var n int
	if err := d.Get(&n, `SELECT COUNT(*) FROM users`); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("demo"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`INSERT INTO companies(name, nip) VALUES (?, ?)`, "Demo Hurt Sp. z o.o.", "5250000000")
	if err != nil {
		return err
	}
	cid, _ := res.LastInsertId()
	ures, err := tx.Exec(
		`INSERT INTO users(company_id, email, password_hash, name) VALUES (?,?,?,?)`,
		cid, "demo@radarowiec.pl", string(hash), "Zakupowiec Demo",
	)
	if err != nil {
		return err
	}
	_, _ = ures.LastInsertId()
	_, err = tx.Exec(
		`INSERT INTO alert_rules(company_id, pct_threshold, abs_threshold, baseline_days) VALUES (?,?,?,?)`,
		cid, 5.0, 0.5, 90,
	)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return SeedDemoInvoices(d, cid)
}

func (d *DB) GetUserByID(id int64) (*User, error) {
	var u User
	err := d.Get(&u, `SELECT id, company_id, email, password_hash, name FROM users WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (d *DB) GetUserByEmail(email string) (*User, error) {
	var u User
	err := d.Get(&u, `SELECT id, company_id, email, password_hash, name FROM users WHERE email = ?`, email)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (d *DB) GetCompany(id int64) (*Company, error) {
	var c Company
	err := d.Get(&c, `SELECT id, name, nip FROM companies WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (d *DB) GetRules(companyID int64) (*AlertRule, error) {
	var r AlertRule
	err := d.Get(&r, `SELECT company_id, pct_threshold, abs_threshold, baseline_days, email_digest, webhook_url FROM alert_rules WHERE company_id = ?`, companyID)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (d *DB) UpdateRules(companyID int64, pct, abs float64, days int, digest int, webhook string) error {
	_, err := d.Exec(
		`UPDATE alert_rules SET pct_threshold=?, abs_threshold=?, baseline_days=?, email_digest=?, webhook_url=? WHERE company_id=?`,
		pct, abs, days, digest, webhook, companyID,
	)
	return err
}

func (d *DB) Audit(companyID int64, actor, action, detail string) {
	_, _ = d.Exec(`INSERT INTO audit_log(company_id, actor, action, detail) VALUES (?,?,?,?)`, companyID, actor, action, detail)
}

func (d *DB) UpsertSupplier(companyID int64, nip, name string) (int64, error) {
	_, err := d.Exec(
		`INSERT INTO suppliers(company_id, nip, name) VALUES (?,?,?)
		 ON CONFLICT(company_id, nip) DO UPDATE SET name=excluded.name`,
		companyID, nip, name,
	)
	if err != nil {
		return 0, err
	}
	var id int64
	err = d.Get(&id, `SELECT id FROM suppliers WHERE company_id=? AND nip=?`, companyID, nip)
	return id, err
}

func (d *DB) UpsertProduct(companyID int64, name, unit, ean string) (int64, string, error) {
	fp := engine.Fingerprint(name, unit, ean)
	norm := engine.NormalizeName(name)
	u := engine.NormalizeName(unit)
	if u == "" {
		u = "szt"
	}
	_, err := d.Exec(
		`INSERT INTO products(company_id, fingerprint, name_norm, unit, ean, display_name)
		 VALUES (?,?,?,?,?,?)
		 ON CONFLICT(company_id, fingerprint) DO UPDATE SET display_name=excluded.display_name`,
		companyID, fp, norm, u, ean, stringsTrim(name),
	)
	if err != nil {
		return 0, fp, err
	}
	var id int64
	err = d.Get(&id, `SELECT id FROM products WHERE company_id=? AND fingerprint=?`, companyID, fp)
	return id, fp, err
}

func stringsTrim(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

type LineIn struct {
	SupplierNIP  string
	SupplierName string
	InvoiceNo    string
	IssueDate    string
	Name         string
	Unit         string
	EAN          string
	Qty          float64
	UnitPrice    float64
	NetAmount    float64
	Source       string
}

func (d *DB) IngestLines(companyID int64, lines []LineIn) (int, error) {
	if len(lines) == 0 {
		return 0, nil
	}
	rules, err := d.GetRules(companyID)
	if err != nil {
		return 0, err
	}
	tx, err := d.Beginx()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	type invKey struct{ sid int64; no, date string }
	invCache := map[invKey]int64{}
	count := 0

	for _, ln := range lines {
		sid, err := upsertSupplierTx(tx, companyID, ln.SupplierNIP, ln.SupplierName)
		if err != nil {
			return 0, err
		}
		var ignored int
		_ = tx.Get(&ignored, `SELECT ignored FROM suppliers WHERE id=?`, sid)
		if ignored == 1 {
			continue
		}
		pid, _, err := upsertProductTx(tx, companyID, ln.Name, ln.Unit, ln.EAN)
		if err != nil {
			return 0, err
		}
		_ = tx.Get(&ignored, `SELECT ignored FROM products WHERE id=?`, pid)
		if ignored == 1 {
			continue
		}
		key := invKey{sid, ln.InvoiceNo, ln.IssueDate}
		invID, ok := invCache[key]
		if !ok {
			src := ln.Source
			if src == "" {
				src = "csv"
			}
			res, err := tx.Exec(
				`INSERT INTO invoices(company_id, supplier_id, number, issue_date, source)
				 VALUES (?,?,?,?,?)
				 ON CONFLICT(company_id, supplier_id, number, issue_date) DO NOTHING`,
				companyID, sid, ln.InvoiceNo, ln.IssueDate, src,
			)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				err = tx.Get(&invID, `SELECT id FROM invoices WHERE company_id=? AND supplier_id=? AND number=? AND issue_date=?`,
					companyID, sid, ln.InvoiceNo, ln.IssueDate)
			} else {
				invID, err = res.LastInsertId()
			}
			if err != nil {
				return 0, err
			}
			invCache[key] = invID
		}
		res, err := tx.Exec(
			`INSERT INTO invoice_lines(invoice_id, product_id, name_raw, qty, unit, unit_price, net_amount)
			 VALUES (?,?,?,?,?,?,?)`,
			invID, pid, ln.Name, ln.Qty, ln.Unit, ln.UnitPrice, ln.NetAmount,
		)
		if err != nil {
			return 0, err
		}
		lineID, _ := res.LastInsertId()
		_, err = tx.Exec(
			`INSERT INTO price_observations(company_id, product_id, supplier_id, invoice_line_id, observed_at, unit_price)
			 VALUES (?,?,?,?,?,?)`,
			companyID, pid, sid, lineID, ln.IssueDate, ln.UnitPrice,
		)
		if err != nil {
			return 0, err
		}
		count++

		baseline, sampleN, err := recomputeBaselineTx(tx, companyID, pid, sid, rules.BaselineDays, ln.IssueDate)
		if err != nil {
			return 0, err
		}
		if sampleN < 2 {
			continue
		}
		// Prefer contract price if set
		var contract sql.NullFloat64
		_ = tx.Get(&contract, `SELECT contract_price FROM contract_prices WHERE company_id=? AND product_id=? AND supplier_id=?`, companyID, pid, sid)
		base := baseline
		if contract.Valid && contract.Float64 > 0 {
			base = contract.Float64
		}
		drift := engine.EvaluateDrift(ln.UnitPrice, base, rules.PctThreshold, rules.AbsThreshold)
		if !drift.Triggered {
			continue
		}
		var exists int
		_ = tx.Get(&exists, `SELECT COUNT(*) FROM alerts WHERE invoice_line_id=?`, lineID)
		if exists > 0 {
			continue
		}
		_, err = tx.Exec(
			`INSERT INTO alerts(company_id, product_id, supplier_id, invoice_line_id, observed_price, baseline_price, delta_abs, delta_pct)
			 VALUES (?,?,?,?,?,?,?,?)`,
			companyID, pid, sid, lineID, ln.UnitPrice, drift.Baseline, drift.DeltaAbs, drift.DeltaPct,
		)
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func upsertSupplierTx(tx *sqlx.Tx, companyID int64, nip, name string) (int64, error) {
	_, err := tx.Exec(
		`INSERT INTO suppliers(company_id, nip, name) VALUES (?,?,?)
		 ON CONFLICT(company_id, nip) DO UPDATE SET name=excluded.name`,
		companyID, nip, name,
	)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.Get(&id, `SELECT id FROM suppliers WHERE company_id=? AND nip=?`, companyID, nip)
	return id, err
}

func upsertProductTx(tx *sqlx.Tx, companyID int64, name, unit, ean string) (int64, string, error) {
	fp := engine.Fingerprint(name, unit, ean)
	norm := engine.NormalizeName(name)
	u := engine.NormalizeName(unit)
	if u == "" {
		u = "szt"
	}
	_, err := tx.Exec(
		`INSERT INTO products(company_id, fingerprint, name_norm, unit, ean, display_name)
		 VALUES (?,?,?,?,?,?)
		 ON CONFLICT(company_id, fingerprint) DO UPDATE SET display_name=excluded.display_name`,
		companyID, fp, norm, u, ean, stringsTrim(name),
	)
	if err != nil {
		return 0, fp, err
	}
	var id int64
	err = tx.Get(&id, `SELECT id FROM products WHERE company_id=? AND fingerprint=?`, companyID, fp)
	return id, fp, err
}

func recomputeBaselineTx(tx *sqlx.Tx, companyID, productID, supplierID int64, days int, asOf string) (float64, int, error) {
	if days <= 0 {
		days = 90
	}
	t, err := time.Parse("2006-01-02", asOf)
	if err != nil {
		t = time.Now()
		asOf = t.Format("2006-01-02")
	}
	from := t.AddDate(0, 0, -days).Format("2006-01-02")
	var prices []float64
	err = tx.Select(&prices,
		`SELECT unit_price FROM price_observations
		 WHERE company_id=? AND product_id=? AND supplier_id=?
		   AND observed_at >= ? AND observed_at < ?
		 ORDER BY observed_at`,
		companyID, productID, supplierID, from, asOf,
	)
	if err != nil {
		return 0, 0, err
	}
	med := engine.Median(prices)
	_, err = tx.Exec(
		`INSERT INTO price_baselines(company_id, product_id, supplier_id, median_price, sample_count, window_from, window_to, updated_at)
		 VALUES (?,?,?,?,?,?,?,datetime('now'))
		 ON CONFLICT(company_id, product_id, supplier_id) DO UPDATE SET
		   median_price=excluded.median_price,
		   sample_count=excluded.sample_count,
		   window_from=excluded.window_from,
		   window_to=excluded.window_to,
		   updated_at=datetime('now')`,
		companyID, productID, supplierID, med, len(prices), from, asOf,
	)
	return med, len(prices), err
}

func (d *DB) Dashboard(companyID int64) (*DashboardStats, error) {
	s := &DashboardStats{}
	_ = d.Get(&s.OpenAlerts, `SELECT COUNT(*) FROM alerts WHERE company_id=? AND status='open'`, companyID)
	_ = d.Get(&s.Suppliers, `SELECT COUNT(*) FROM suppliers WHERE company_id=? AND ignored=0`, companyID)
	_ = d.Get(&s.Products, `SELECT COUNT(*) FROM products WHERE company_id=? AND ignored=0`, companyID)
	_ = d.Get(&s.Invoices, `SELECT COUNT(*) FROM invoices WHERE company_id=?`, companyID)
	_ = d.Get(&s.AvgOpenDelta, `SELECT COALESCE(AVG(delta_pct),0) FROM alerts WHERE company_id=? AND status='open'`, companyID)
	err := d.Select(&s.RecentAlerts, `
		SELECT a.id, p.display_name AS product_name, s.name AS supplier_name,
		       a.observed_price, a.baseline_price, a.delta_abs, a.delta_pct, a.status, a.created_at,
		       i.number AS invoice_number
		FROM alerts a
		JOIN products p ON p.id=a.product_id
		JOIN suppliers s ON s.id=a.supplier_id
		JOIN invoice_lines il ON il.id=a.invoice_line_id
		JOIN invoices i ON i.id=il.invoice_id
		WHERE a.company_id=?
		ORDER BY a.created_at DESC
		LIMIT 8`, companyID)
	if err != nil {
		return nil, err
	}
	err = d.Select(&s.TopInflation, `
		SELECT s.name AS supplier_name,
		       COUNT(*) AS alert_count,
		       AVG(a.delta_pct) AS avg_delta_pct,
		       MAX(a.delta_pct) AS max_delta_pct
		FROM alerts a
		JOIN suppliers s ON s.id=a.supplier_id
		WHERE a.company_id=? AND a.created_at >= date('now','-30 day')
		GROUP BY s.id
		ORDER BY avg_delta_pct DESC
		LIMIT 5`, companyID)
	return s, err
}

func (d *DB) ListAlerts(companyID int64, status string) ([]AlertRow, error) {
	q := `
		SELECT a.id, p.display_name AS product_name, s.name AS supplier_name,
		       a.observed_price, a.baseline_price, a.delta_abs, a.delta_pct, a.status, a.created_at,
		       i.number AS invoice_number
		FROM alerts a
		JOIN products p ON p.id=a.product_id
		JOIN suppliers s ON s.id=a.supplier_id
		JOIN invoice_lines il ON il.id=a.invoice_line_id
		JOIN invoices i ON i.id=il.invoice_id
		WHERE a.company_id=?`
	args := []any{companyID}
	if status != "" && status != "all" {
		q += ` AND a.status=?`
		args = append(args, status)
	}
	q += ` ORDER BY a.created_at DESC LIMIT 200`
	var rows []AlertRow
	err := d.Select(&rows, q, args...)
	return rows, err
}

func (d *DB) ResolveAlert(companyID, alertID int64) error {
	_, err := d.Exec(
		`UPDATE alerts SET status='resolved', resolved_at=datetime('now') WHERE id=? AND company_id=?`,
		alertID, companyID,
	)
	return err
}

type SupplierRow struct {
	ID         int64   `db:"id"`
	NIP        string  `db:"nip"`
	Name       string  `db:"name"`
	Ignored    int     `db:"ignored"`
	AlertCount int     `db:"alert_count"`
	AvgDelta   float64 `db:"avg_delta"`
}

func (d *DB) ListSuppliers(companyID int64) ([]SupplierRow, error) {
	var rows []SupplierRow
	err := d.Select(&rows, `
		SELECT s.id, s.nip, s.name, s.ignored,
		       COALESCE((SELECT COUNT(*) FROM alerts a WHERE a.supplier_id=s.id AND a.status='open'),0) AS alert_count,
		       COALESCE((SELECT AVG(delta_pct) FROM alerts a WHERE a.supplier_id=s.id AND a.status='open'),0) AS avg_delta
		FROM suppliers s
		WHERE s.company_id=?
		ORDER BY alert_count DESC, s.name`, companyID)
	return rows, err
}

func (d *DB) SetSupplierIgnored(companyID, id int64, ignored bool) error {
	v := 0
	if ignored {
		v = 1
	}
	_, err := d.Exec(`UPDATE suppliers SET ignored=? WHERE id=? AND company_id=?`, v, id, companyID)
	return err
}

type InvoiceRow struct {
	ID           int64   `db:"id"`
	Number       string  `db:"number"`
	IssueDate    string  `db:"issue_date"`
	SupplierName string  `db:"supplier_name"`
	Source       string  `db:"source"`
	LineCount    int     `db:"line_count"`
	TotalNet     float64 `db:"total_net"`
}

func (d *DB) ListInvoices(companyID int64) ([]InvoiceRow, error) {
	var rows []InvoiceRow
	err := d.Select(&rows, `
		SELECT i.id, i.number, i.issue_date, s.name AS supplier_name, i.source,
		       (SELECT COUNT(*) FROM invoice_lines il WHERE il.invoice_id=i.id) AS line_count,
		       (SELECT COALESCE(SUM(net_amount),0) FROM invoice_lines il WHERE il.invoice_id=i.id) AS total_net
		FROM invoices i
		JOIN suppliers s ON s.id=i.supplier_id
		WHERE i.company_id=?
		ORDER BY i.issue_date DESC, i.id DESC
		LIMIT 100`, companyID)
	return rows, err
}

func (d *DB) InflationReport(companyID int64) ([]SupplierInflation, error) {
	var rows []SupplierInflation
	err := d.Select(&rows, `
		SELECT s.name AS supplier_name,
		       COUNT(*) AS alert_count,
		       AVG(a.delta_pct) AS avg_delta_pct,
		       MAX(a.delta_pct) AS max_delta_pct
		FROM alerts a
		JOIN suppliers s ON s.id=a.supplier_id
		WHERE a.company_id=? AND a.created_at >= date('now','-7 day')
		GROUP BY s.id
		ORDER BY avg_delta_pct DESC`, companyID)
	return rows, err
}
