-- An organisation's balance as a running sum, kept by a trigger on
-- billing_entries. billing.charge read SUM(amount_cents) over the org's
-- whole history while holding the org row's lock, on every phone
-- joining; it reads this column instead.
ALTER TABLE organizations ADD COLUMN balance_cents BIGINT NOT NULL DEFAULT 0;

UPDATE organizations o
   SET balance_cents = s.total
  FROM (SELECT org_id, SUM(amount_cents) AS total FROM billing_entries GROUP BY org_id) s
 WHERE s.org_id = o.id;

-- Every write to billing_entries moves the balance by the difference.
-- Rows deleted by the organisation's own deletion update nothing: the
-- row is gone.
CREATE OR REPLACE FUNCTION zv_billing_entries_balance() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        UPDATE organizations SET balance_cents = balance_cents - OLD.amount_cents WHERE id = OLD.org_id;
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        UPDATE organizations SET balance_cents = balance_cents + NEW.amount_cents WHERE id = NEW.org_id;
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER billing_entries_balance
    AFTER INSERT OR DELETE OR UPDATE OF amount_cents, org_id ON billing_entries
    FOR EACH ROW
    EXECUTE FUNCTION zv_billing_entries_balance();

-- Retention (internal/retention): finished outbox rows and expired
-- sessions and verifications, oldest first.
CREATE INDEX IF NOT EXISTS idx_mail_outbox_done ON mail_outbox (created_at) WHERE status IN ('sent', 'dead');
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_done ON webhook_deliveries (created_at) WHERE status IN ('delivered', 'dead');
CREATE INDEX IF NOT EXISTS idx_graph_effect_outbox_done ON graph_effect_outbox (created_at) WHERE delivered_at IS NOT NULL OR dead_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions (expires_at);
CREATE INDEX IF NOT EXISTS idx_slot_sessions_expires ON slot_sessions (expires_at);
CREATE INDEX IF NOT EXISTS idx_email_verifications_expires ON email_verifications (expires_at);
