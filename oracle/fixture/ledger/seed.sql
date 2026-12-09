-- Copyright 2026 Marcelo Cantos
-- SPDX-License-Identifier: Apache-2.0
--
-- Starting data: two tenants. Account ids are unique across tenants, so a
-- query that forgets its tenant finds the other tenant's account.

INSERT INTO accounts (id, tenant, owner, balance, updated_at) VALUES
    ('a1', 't1', 'alice', 100.00, '2026-01-01T00:00:00Z'),
    ('a2', 't1', 'alice', 100.00, '2026-01-01T00:00:00Z'),
    ('a3', 't1', 'bob',     5.00, '2026-01-01T00:00:00Z'),
    ('b1', 't2', 'carol', 200.00, '2026-01-01T00:00:00Z'),
    ('b2', 't2', 'carol',  50.00, '2026-01-01T00:00:00Z');
