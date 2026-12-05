CREATE TABLE IF NOT EXISTS opname_sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL CHECK (account_id > 0),
    database_id INTEGER NOT NULL CHECK (database_id > 0),
    account_name TEXT NOT NULL,
    database_alias TEXT NOT NULL,
    opname_order_id INTEGER NOT NULL DEFAULT 0 CHECK (opname_order_id >= 0),
    opname_order_number TEXT NOT NULL DEFAULT '',
    warehouse_id INTEGER NOT NULL CHECK (warehouse_id > 0),
    warehouse_name TEXT NOT NULL DEFAULT '',
    blind_mode INTEGER NOT NULL DEFAULT 1 CHECK (blind_mode IN (0, 1)),
    trans_date TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed')),
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    locked_by TEXT NOT NULL DEFAULT '',
    lock_token TEXT NOT NULL DEFAULT '',
    locked_at DATETIME,
    created_by TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_opname_sessions_list ON opname_sessions(id DESC);

CREATE TABLE IF NOT EXISTS opname_lines (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    opname_session_id INTEGER NOT NULL REFERENCES opname_sessions(id) ON DELETE CASCADE,
    line_order INTEGER NOT NULL CHECK (line_order >= 0),
    order_detail_id INTEGER NOT NULL DEFAULT 0,
    accurate_item_id INTEGER NOT NULL CHECK (accurate_item_id > 0),
    item_no TEXT NOT NULL CHECK (length(item_no) > 0),
    item_name TEXT NOT NULL CHECK (length(item_name) > 0),
    upc_no TEXT NOT NULL DEFAULT '',
    unit_id INTEGER NOT NULL DEFAULT 0,
    unit_name TEXT NOT NULL CHECK (length(unit_name) > 0),
    unit_ratio REAL NOT NULL DEFAULT 1 CHECK (unit_ratio > 0),
    available_units_json TEXT NOT NULL DEFAULT '[]',
    manage_sn INTEGER NOT NULL DEFAULT 0 CHECK (manage_sn IN (0, 1)),
    force_sn INTEGER NOT NULL DEFAULT 0 CHECK (force_sn IN (0, 1)),
    manage_expired INTEGER NOT NULL DEFAULT 0 CHECK (manage_expired IN (0, 1)),
    serial_number_type TEXT NOT NULL DEFAULT '',
    book_qty REAL NOT NULL DEFAULT 0,
    counted_qty REAL NOT NULL DEFAULT 0 CHECK (counted_qty >= 0),
    exported_qty REAL NOT NULL DEFAULT 0 CHECK (exported_qty >= 0),
    stock_fetched_at DATETIME,
    notes TEXT NOT NULL DEFAULT '',
    UNIQUE (opname_session_id, accurate_item_id, unit_name)
);
CREATE INDEX IF NOT EXISTS idx_opname_lines_session ON opname_lines(opname_session_id, line_order);

CREATE TABLE IF NOT EXISTS opname_line_serials (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    opname_line_id INTEGER NOT NULL REFERENCES opname_lines(id) ON DELETE CASCADE,
    serial_number TEXT NOT NULL CHECK (length(serial_number) > 0),
    quantity REAL NOT NULL DEFAULT 1 CHECK (quantity > 0),
    expired_date TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (opname_line_id, serial_number)
);

CREATE TABLE IF NOT EXISTS opname_export_batches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    opname_session_id INTEGER NOT NULL REFERENCES opname_sessions(id) ON DELETE CASCADE,
    mode TEXT NOT NULL CHECK (mode IN ('full', 'incremental')),
    row_count INTEGER NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    exported_by TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS opname_warehouse_scopes (
    account_id INTEGER NOT NULL CHECK (account_id > 0),
    database_id INTEGER NOT NULL CHECK (database_id > 0),
    warehouse_id INTEGER NOT NULL CHECK (warehouse_id > 0),
    warehouse_name TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (account_id, database_id, warehouse_id)
);

INSERT INTO role_permissions(role_id, permission)
SELECT id, 'opname:read' FROM roles WHERE name IN ('user', 'admin')
  AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v1')
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id, permission)
SELECT id, 'opname:write' FROM roles WHERE name IN ('user', 'admin')
  AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v1')
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id, permission)
SELECT id, 'opname:export' FROM roles WHERE name IN ('user', 'admin')
  AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v1')
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id, permission)
SELECT id, 'opname:review' FROM roles WHERE name = 'admin'
  AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v1')
ON CONFLICT DO NOTHING;
INSERT INTO migration_markers(name)
SELECT 'opname_permissions_v1'
WHERE NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v1');
