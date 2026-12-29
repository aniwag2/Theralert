-- Requests from family members, approved or declined by admins (issue #14).
CREATE TABLE IF NOT EXISTS requests (
    id         BIGSERIAL PRIMARY KEY,
    org_id     BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    group_id   BIGINT REFERENCES groups(id) ON DELETE SET NULL,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    details    TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','declined')),
    admin_note TEXT NOT NULL DEFAULT '',
    decided_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_requests_org ON requests(org_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_requests_user ON requests(user_id, created_at DESC);
