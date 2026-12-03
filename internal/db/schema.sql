PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS companies (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  nip TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  email TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  name TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS alert_rules (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL UNIQUE REFERENCES companies(id) ON DELETE CASCADE,
  pct_threshold REAL NOT NULL DEFAULT 5.0,
  abs_threshold REAL NOT NULL DEFAULT 0.5,
  baseline_days INTEGER NOT NULL DEFAULT 90,
  email_digest INTEGER NOT NULL DEFAULT 1,
  webhook_url TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS suppliers (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  nip TEXT NOT NULL,
  name TEXT NOT NULL,
  ignored INTEGER NOT NULL DEFAULT 0,
  UNIQUE(company_id, nip)
);

CREATE TABLE IF NOT EXISTS products (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  fingerprint TEXT NOT NULL,
  name_norm TEXT NOT NULL,
  unit TEXT NOT NULL DEFAULT 'szt',
  ean TEXT NOT NULL DEFAULT '',
  display_name TEXT NOT NULL,
  ignored INTEGER NOT NULL DEFAULT 0,
  UNIQUE(company_id, fingerprint)
);

CREATE TABLE IF NOT EXISTS invoices (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  supplier_id INTEGER NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
  number TEXT NOT NULL,
  issue_date TEXT NOT NULL,
  currency TEXT NOT NULL DEFAULT 'PLN',
  source TEXT NOT NULL DEFAULT 'csv',
  external_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  UNIQUE(company_id, supplier_id, number, issue_date)
);

CREATE TABLE IF NOT EXISTS invoice_lines (
  id INTEGER PRIMARY KEY,
  invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  name_raw TEXT NOT NULL,
  qty REAL NOT NULL,
  unit TEXT NOT NULL,
  unit_price REAL NOT NULL,
  net_amount REAL NOT NULL
);

CREATE TABLE IF NOT EXISTS price_observations (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  supplier_id INTEGER NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
  invoice_line_id INTEGER NOT NULL REFERENCES invoice_lines(id) ON DELETE CASCADE,
  observed_at TEXT NOT NULL,
  unit_price REAL NOT NULL
);

CREATE TABLE IF NOT EXISTS price_baselines (
  company_id INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  supplier_id INTEGER NOT NULL,
  median_price REAL NOT NULL,
  sample_count INTEGER NOT NULL,
  window_from TEXT NOT NULL,
  window_to TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT (datetime('now')),
  PRIMARY KEY (company_id, product_id, supplier_id)
);

CREATE TABLE IF NOT EXISTS contract_prices (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  supplier_id INTEGER NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
  contract_price REAL NOT NULL,
  valid_from TEXT NOT NULL,
  UNIQUE(company_id, product_id, supplier_id)
);

CREATE TABLE IF NOT EXISTS alerts (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  supplier_id INTEGER NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
  invoice_line_id INTEGER NOT NULL REFERENCES invoice_lines(id) ON DELETE CASCADE,
  observed_price REAL NOT NULL,
  baseline_price REAL NOT NULL,
  delta_abs REAL NOT NULL,
  delta_pct REAL NOT NULL,
  status TEXT NOT NULL DEFAULT 'open',
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  resolved_at TEXT
);

CREATE TABLE IF NOT EXISTS audit_log (
  id INTEGER PRIMARY KEY,
  company_id INTEGER NOT NULL,
  actor TEXT NOT NULL,
  action TEXT NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_obs_product ON price_observations(company_id, product_id, supplier_id, observed_at);
CREATE INDEX IF NOT EXISTS idx_alerts_open ON alerts(company_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_invoices_date ON invoices(company_id, issue_date DESC);
