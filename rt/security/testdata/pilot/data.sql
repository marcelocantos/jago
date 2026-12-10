-- The pilot's own user (its data.sql: admin / admin, three roles), and
-- three more for the cases it has no row for. Every password is "admin"
-- under the pilot's BCrypt hash.
INSERT INTO users(username, password, enabled) VALUES
  ('admin', '$2a$10$ymaklWBnpBKlgdMgkjWVF.GMGyvH8aDuTK.glFOaKw712LHtRRymS', TRUE),
  ('vet',   '$2a$10$ymaklWBnpBKlgdMgkjWVF.GMGyvH8aDuTK.glFOaKw712LHtRRymS', TRUE),
  ('off',   '$2a$10$ymaklWBnpBKlgdMgkjWVF.GMGyvH8aDuTK.glFOaKw712LHtRRymS', FALSE),
  ('bare',  '$2a$10$ymaklWBnpBKlgdMgkjWVF.GMGyvH8aDuTK.glFOaKw712LHtRRymS', TRUE);
INSERT INTO roles (username, role) VALUES
  ('admin', 'ROLE_OWNER_ADMIN'), ('admin', 'ROLE_VET_ADMIN'), ('admin', 'ROLE_ADMIN'),
  ('vet', 'ROLE_VET_ADMIN'),
  ('off', 'ROLE_OWNER_ADMIN');
