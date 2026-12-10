-- Users covering bcrypt $2a/04, $2b/05, $2y/06, $2a/10, {noop}, malformed hashes, disabled, no authorities, case-differing authorities.
INSERT INTO sec_users (uname, pwd, active) VALUES
    ('alice_2a',    '{bcrypt}$2a$04$abcdefghijklmnopqrstuu2r9OfJnfCsdneAXAGHnS4UpFFP8WIrW', TRUE),
    ('bob_2b',      '{bcrypt}$2b$05$abcdefghijklmnopqrstuuOQiyCxlgf/oeuTqixKmWdcYUh4Hjl0a', TRUE),
    ('carol_2y',    '{bcrypt}$2y$06$abcdefghijklmnopqrstuuxLa0AkDDSrQ9VwNnETzOsObiucpMYgC', TRUE),
    ('dave_10',     '{bcrypt}$2a$10$abcdefghijklmnopqrstuuqflPDzB6gcMhKa1rZqKiun2YGL5sa2u', TRUE),
    ('eve_noop',    '{noop}secret', TRUE),
    ('disabled_u',  '{noop}secret', FALSE),
    ('noauth_u',    '{noop}secret', TRUE),
    ('case_u',      '{noop}secret', TRUE),
    ('bad_bcrypt',  '{bcrypt}not-a-valid-bcrypt-hash', TRUE),
    ('bad_prefix',  '{unknown}secret', TRUE),
    ('no_prefix',   'secret', TRUE);

INSERT INTO sec_auths (uname, auth) VALUES
    ('alice_2a',   'ROLE_ADMIN'),
    ('alice_2a',   'perm:read'),
    ('bob_2b',     'ROLE_USER'),
    ('carol_2y',   'ROLE_ADMIN'),
    ('dave_10',    'ROLE_USER'),
    ('eve_noop',   'ROLE_USER'),
    ('disabled_u', 'ROLE_ADMIN'),
    ('case_u',     'ROLE_admin'),
    ('case_u',     'perm:Read'),
    ('bad_bcrypt', 'ROLE_USER'),
    ('bad_prefix', 'ROLE_USER'),
    ('no_prefix',  'ROLE_USER');
