-- Run before every scenario by the harness, on its own connection.
TRUNCATE account, entry, deferred_ref, typed, audit, person RESTART IDENTITY CASCADE;
DROP TABLE IF EXISTS scratch;
INSERT INTO account (id, owner, balance, active, note) VALUES
    (1, 'alice', 100.00, true, NULL),
    (2, 'bob', 50.50, true, 'second'),
    (3, 'carol', 0.00, false, 'closed');
INSERT INTO entry (account_id, amount, memo, created_at) VALUES
    (1, 10.00, 'open', '2024-03-01 09:30:00'),
    (1, -2.50, NULL, '2024-03-02 10:00:00'),
    (2, 50.50, 'open', '2024-03-03 11:15:30.123456');
INSERT INTO typed VALUES
    (1, true, 7, 42, 9000000000, 1.5, 2.25, 1234.560000, 'text value', 'varchar value', 'ab',
     '2024-02-29', '13:45:10', '2024-02-29 13:45:10.5', '2024-02-29 13:45:10.5+00',
     '123e4567-e89b-12d3-a456-426614174000', '\x00017f80ff', '{"k": [1, 2]}', '{1,2,3}'),
    (2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL,
     NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL);
INSERT INTO person VALUES (1, 'ann', 'happy', '{a,b}'), (2, 'ben', NULL, NULL);
