ALTER TABLE outbox_events ADD COLUMN IF NOT EXISTS error_message TEXT;
