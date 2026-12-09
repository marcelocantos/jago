-- Copyright 2026 Marcelo Cantos
-- SPDX-License-Identifier: Apache-2.0
--
-- Schema of the ledger fixture. The suite owns it: the oracle loads it
-- into the template database, so every implementation sees the same one.

CREATE TABLE accounts (
    id         text PRIMARY KEY,
    tenant     text NOT NULL,
    owner      text NOT NULL,
    balance    numeric(19, 2) NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE transfers (
    id           uuid PRIMARY KEY,
    tenant       text NOT NULL,
    from_account text NOT NULL REFERENCES accounts (id),
    to_account   text NOT NULL REFERENCES accounts (id),
    amount       numeric(19, 2) NOT NULL,
    status       text NOT NULL,
    created_at   timestamptz NOT NULL
);

CREATE TABLE entries (
    id          bigserial PRIMARY KEY,
    tenant      text NOT NULL,
    transfer_id uuid NOT NULL REFERENCES transfers (id),
    account_id  text NOT NULL REFERENCES accounts (id),
    delta       numeric(19, 2) NOT NULL,
    created_at  timestamptz NOT NULL
);
