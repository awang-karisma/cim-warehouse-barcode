ALTER TABLE opname_sessions ADD COLUMN type_auto_number INTEGER NOT NULL DEFAULT 0;
ALTER TABLE opname_sessions ADD COLUMN submit_status TEXT NOT NULL DEFAULT 'draft' CHECK (submit_status IN ('draft', 'reviewed', 'submitting', 'submitted', 'submit_unknown', 'submit_failed'));
ALTER TABLE opname_sessions ADD COLUMN unique_data_number INTEGER;
ALTER TABLE opname_sessions ADD COLUMN submit_started_unix_ms INTEGER;
ALTER TABLE opname_sessions ADD COLUMN accurate_result_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE opname_sessions ADD COLUMN accurate_result_number TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN submit_error TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN reviewed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN submitted_by TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN reviewed_at DATETIME;
ALTER TABLE opname_sessions ADD COLUMN submitted_at DATETIME;
CREATE UNIQUE INDEX IF NOT EXISTS idx_opname_sessions_unique_data_number ON opname_sessions(unique_data_number);

CREATE TABLE IF NOT EXISTS opname_scan_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    opname_session_id INTEGER NOT NULL REFERENCES opname_sessions(id) ON DELETE CASCADE,
    opname_line_id INTEGER NOT NULL DEFAULT 0,
    accurate_item_id INTEGER NOT NULL CHECK (accurate_item_id > 0),
    item_no TEXT NOT NULL DEFAULT '',
    unit_name TEXT NOT NULL DEFAULT '',
    scanned_code TEXT NOT NULL DEFAULT '',
    delta_qty REAL NOT NULL DEFAULT 1,
    actor TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_opname_scan_events_session ON opname_scan_events(opname_session_id, id DESC);

INSERT INTO role_permissions(role_id, permission)
SELECT id, 'opname:submit' FROM roles WHERE name = 'admin'
  AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v2')
ON CONFLICT DO NOTHING;
INSERT INTO migration_markers(name)
SELECT 'opname_permissions_v2'
WHERE NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v2');
