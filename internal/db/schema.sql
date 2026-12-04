CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  email TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS profiles (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  business_name TEXT NOT NULL DEFAULT '',
  nip TEXT NOT NULL DEFAULT '',
  -- ryczalt | liniowy | skala
  tax_form TEXT NOT NULL DEFAULT 'ryczalt',
  ryczalt_rate REAL NOT NULL DEFAULT 12.0,
  -- monthly | quarterly
  pit_period TEXT NOT NULL DEFAULT 'monthly',
  vat_payer INTEGER NOT NULL DEFAULT 0,
  zus_spoleczne_monthly REAL NOT NULL DEFAULT 1600.0,
  zus_zdrowotne_monthly REAL NOT NULL DEFAULT 450.0,
  safety_buffer REAL NOT NULL DEFAULT 2000.0,
  year_start_month INTEGER NOT NULL DEFAULT 1,
  pkd_codes TEXT NOT NULL DEFAULT '',
  business_desc TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS transactions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  -- income | expense
  kind TEXT NOT NULL,
  amount_net REAL NOT NULL,
  vat_amount REAL NOT NULL DEFAULT 0,
  category TEXT NOT NULL DEFAULT 'inne',
  -- for expense: whether deductible against tax base (liniowy/skala)
  tax_deductible INTEGER NOT NULL DEFAULT 1,
  occurred_on TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_tx_user_date ON transactions(user_id, occurred_on);

CREATE TABLE IF NOT EXISTS tax_payments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  -- pit | zus | vat | other
  kind TEXT NOT NULL,
  amount REAL NOT NULL,
  paid_on TEXT NOT NULL,
  period_label TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS deadline_acks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  deadline_key TEXT NOT NULL,
  acked_at TEXT NOT NULL DEFAULT (datetime('now')),
  UNIQUE(user_id, deadline_key)
);

CREATE TABLE IF NOT EXISTS ksef_settings (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  env TEXT NOT NULL DEFAULT 'test',
  token_enc TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 0,
  last_sync_at TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS ksef_invoices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ksef_number TEXT NOT NULL,
  invoice_number TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  issue_date TEXT NOT NULL,
  net_amount REAL NOT NULL DEFAULT 0,
  vat_amount REAL NOT NULL DEFAULT 0,
  counterparty_nip TEXT NOT NULL DEFAULT '',
  counterparty_name TEXT NOT NULL DEFAULT '',
  transaction_id INTEGER,
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  UNIQUE(user_id, ksef_number)
);

CREATE INDEX IF NOT EXISTS idx_ksef_inv_user ON ksef_invoices(user_id, issue_date);
