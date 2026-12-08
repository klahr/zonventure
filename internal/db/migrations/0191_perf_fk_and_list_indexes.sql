-- Indexes for lists and sweeps that otherwise read a whole table.

-- Ticket sales by org (admin.ListTicketSales): a sale is an org's
-- through its event, its party offer, the org that sold it or the org
-- that bought it. events(org_id) and party_offers(org_id, …) are indexed
-- already; these are the purchase side.
CREATE INDEX IF NOT EXISTS idx_ticket_purchases_party_offer ON ticket_purchases (party_offer_id) WHERE party_offer_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_purchases_seller_org ON ticket_purchases (seller_org_id) WHERE seller_org_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_purchases_buyer_org ON ticket_purchases (buyer_org_id) WHERE buyer_org_id IS NOT NULL;

-- Foreign keys an event's deletion (parties pruned by retention, orgs
-- and users deleted) checks or cascades through. Without these each
-- deleted event scans each table.
CREATE INDEX IF NOT EXISTS idx_graph_effect_outbox_event ON graph_effect_outbox (event_id);
CREATE INDEX IF NOT EXISTS idx_adventure_graphs_event ON adventure_graphs (event_id) WHERE event_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_partner_products_event ON partner_products (event_id);
CREATE INDEX IF NOT EXISTS idx_media_upload_tickets_event ON media_upload_tickets (event_id) WHERE event_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_billing_entries_event ON billing_entries (event_id) WHERE event_id IS NOT NULL;

-- Foreign keys a graph's deletion checks (a party's or a round's own
-- graph copy goes with its event).
CREATE INDEX IF NOT EXISTS idx_events_graph ON events (graph_id) WHERE graph_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_events_next_graph ON events (next_graph_id) WHERE next_graph_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_event_rounds_graph ON event_rounds (graph_id) WHERE graph_id IS NOT NULL;

-- The org admin's auth log (admin.ListAuthEvents): events about the org
-- itself, newest first.
CREATE INDEX IF NOT EXISTS idx_auth_events_org ON auth_events (org_id, id DESC) WHERE org_id IS NOT NULL;

-- The live console's last activity per team (admin.buildEventDetail).
CREATE INDEX IF NOT EXISTS idx_event_activity_team_ts ON event_activity (team_id, created_at DESC) WHERE team_id IS NOT NULL;

-- The retention sweep of processed webhook ids.
CREATE INDEX IF NOT EXISTS idx_processed_webhook_events_received ON processed_webhook_events (received_at);
