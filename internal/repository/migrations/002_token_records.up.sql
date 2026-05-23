CREATE TABLE IF NOT EXISTS token_records (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  scope TEXT NOT NULL,
  hash TEXT NOT NULL UNIQUE,
  upload_id UUID REFERENCES uploads(id),
  caregiver_id UUID REFERENCES caregivers(id),
  used BOOLEAN NOT NULL DEFAULT false,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS token_records_expires_at_idx ON token_records (expires_at);
CREATE INDEX IF NOT EXISTS token_records_scope_idx ON token_records (scope);
