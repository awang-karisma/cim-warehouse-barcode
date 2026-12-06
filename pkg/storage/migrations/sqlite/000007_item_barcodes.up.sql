CREATE TABLE IF NOT EXISTS item_barcodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL CHECK (account_id > 0),
    database_id INTEGER NOT NULL CHECK (database_id > 0),
    barcode TEXT NOT NULL,
    accurate_item_id INTEGER NOT NULL CHECK (accurate_item_id > 0),
    item_no TEXT NOT NULL,
    item_name TEXT NOT NULL,
    unit_name TEXT NOT NULL DEFAULT '',
    qty_per_scan REAL NOT NULL DEFAULT 1 CHECK (qty_per_scan > 0),
    is_carton INTEGER NOT NULL DEFAULT 0 CHECK (is_carton IN (0, 1)),
    notes TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (account_id, database_id, barcode)
);

CREATE INDEX IF NOT EXISTS idx_item_barcodes_lookup ON item_barcodes(account_id, database_id, barcode);
