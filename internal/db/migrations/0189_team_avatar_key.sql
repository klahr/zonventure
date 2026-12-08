-- An unguessable part of each team picture's address
-- (/adventure-assets/team-avatar/{id}/{key}), so the pictures can't be
-- walked by the sequential team id. Every row, old and new, gets its own.
ALTER TABLE teams ADD COLUMN avatar_key TEXT NOT NULL DEFAULT gen_random_uuid()::text;
