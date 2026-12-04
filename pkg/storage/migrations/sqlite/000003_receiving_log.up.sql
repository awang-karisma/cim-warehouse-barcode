CREATE TABLE IF NOT EXISTS receiving_logs (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 account_id INTEGER NOT NULL CHECK (account_id > 0),
 database_id INTEGER NOT NULL CHECK (database_id > 0),
 account_name TEXT NOT NULL,
 database_alias TEXT NOT NULL,
 vendor_id INTEGER NOT NULL DEFAULT 0,
 warehouse_id INTEGER NOT NULL DEFAULT 0,
 type_auto_number INTEGER NOT NULL DEFAULT 0,
 vendor_no TEXT NOT NULL DEFAULT '',
 supplier_name TEXT NOT NULL DEFAULT '',
 warehouse_name TEXT NOT NULL DEFAULT '',
 surat_jalan_no TEXT NOT NULL DEFAULT '',
 receive_date TEXT NOT NULL DEFAULT '',
 notes TEXT NOT NULL DEFAULT '',
 is_sample INTEGER NOT NULL DEFAULT 0 CHECK (is_sample IN (0,1)),
 status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','reviewed','submitting','submitted','submit_unknown','submit_failed')),
 revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
 unique_data_number INTEGER UNIQUE,
 submit_started_unix_ms INTEGER,
 bg_pid TEXT NOT NULL DEFAULT '',
 accurate_receipt_id INTEGER NOT NULL DEFAULT 0,
 accurate_receipt_number TEXT NOT NULL DEFAULT '',
 submit_error TEXT NOT NULL DEFAULT '',
 created_by TEXT NOT NULL,
 reviewed_by TEXT NOT NULL DEFAULT '',
 submitted_by TEXT NOT NULL DEFAULT '',
 reviewed_at DATETIME,
 submitted_at DATETIME,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_receiving_logs_list ON receiving_logs(id DESC);
CREATE TABLE IF NOT EXISTS receiving_log_lines (
 receiving_log_id INTEGER NOT NULL REFERENCES receiving_logs(id) ON DELETE CASCADE,
 line_order INTEGER NOT NULL CHECK (line_order >= 0),
 accurate_item_id INTEGER NOT NULL CHECK (accurate_item_id > 0),
 item_no TEXT NOT NULL CHECK (length(item_no) > 0),
 item_name TEXT NOT NULL CHECK (length(item_name) > 0),
 unit_name TEXT NOT NULL CHECK (length(unit_name) > 0),
 expected_qty REAL,
 carton_count INTEGER NOT NULL DEFAULT 0 CHECK (carton_count >= 0),
 piece_count INTEGER NOT NULL DEFAULT 0 CHECK (piece_count >= 0),
 received_qty REAL NOT NULL DEFAULT 0 CHECK (received_qty >= 0),
 label_copies INTEGER NOT NULL DEFAULT 0 CHECK (label_copies >= 0),
 notes TEXT NOT NULL DEFAULT '',
 PRIMARY KEY (receiving_log_id,line_order),
 CHECK (expected_qty IS NULL OR expected_qty >= 0)
);
INSERT INTO role_permissions(role_id,permission)
 SELECT id,'receiving:read' FROM roles WHERE name IN ('user','admin')
   AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='receiving_permissions_v1')
 ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission)
 SELECT id,'receiving:write' FROM roles WHERE name IN ('user','admin')
   AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='receiving_permissions_v1')
 ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission)
 SELECT id,'receiving:review' FROM roles WHERE name IN ('user','admin')
   AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='receiving_permissions_v1')
 ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission)
 SELECT id,'receiving:submit' FROM roles WHERE name='admin'
   AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='receiving_permissions_v1')
 ON CONFLICT DO NOTHING;
INSERT INTO migration_markers(name)
 SELECT 'receiving_permissions_v1'
 WHERE NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='receiving_permissions_v1');
