-- The outbox carries attachments, so bulk event mail with a calendar
-- (.ics) file — invitations to every team, a cancellation to every
-- team — is queued rather than sent over SMTP inside the request.
-- A JSON array of {"Filename", "ContentType", "Bytes" (base64)}.
ALTER TABLE mail_outbox ADD COLUMN attachments JSONB NOT NULL DEFAULT '[]';
