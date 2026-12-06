ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS type_auto_number BIGINT NOT NULL DEFAULT 0;
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS submit_status TEXT NOT NULL DEFAULT 'draft' CHECK (submit_status IN ('draft', 'reviewed', 'submitting', 'submitted', 'submit_unknown', 'submit_failed'));
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS unique_data_number BIGINT;
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS submit_started_unix_ms BIGINT;
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS accurate_result_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS accurate_result_number TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS submit_error TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS reviewed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS submitted_by TEXT NOT NULL DEFAULT '';
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMPTZ;
ALTER TABLE opname_sessions ADD COLUMN IF NOT EXISTS submitted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS idx_opname_sessions_unique_data_number ON opname_sessions(unique_data_number);

CREATE TABLE IF NOT EXISTS opname_scan_events (
    id BIGSERIAL PRIMARY KEY,
    opname_session_id BIGINT NOT NULL REFERENCES opname_sessions(id) ON DELETE CASCADE,
    opname_line_id BIGINT NOT NULL DEFAULT 0,
    accurate_item_id BIGINT NOT NULL CHECK (accurate_item_id > 0),
    item_no TEXT NOT NULL DEFAULT '',
    unit_name TEXT NOT NULL DEFAULT '',
    scanned_code TEXT NOT NULL DEFAULT '',
    delta_qty DOUBLE PRECISION NOT NULL DEFAULT 1,
    actor TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_opname_scan_events_session ON opname_scan_events(opname_session_id, id DESC);

INSERT INTO role_permissions(role_id, permission)
SELECT id, 'opname:submit' FROM roles WHERE name = 'admin'
  AND NOT EXISTS(SELECT 1 FROM migration_markers WHERE name='opname_permissions_v2')
ON CONFLICT DO NOTHING;
INSERT INTO migration_markers(name) VALUES ('opname_permissions_v2') ON CONFLICT DO NOTHING;
