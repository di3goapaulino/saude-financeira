-- Esquema do Saude Financeira. Pode ser executado mais de uma vez.
-- Valores em dinheiro sao inteiros em centavos.

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    email         TEXT NOT NULL DEFAULT '',
    password_salt BYTEA,
    password_hash BYTEA,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS users_email_unico ON users (email) WHERE email <> '';

CREATE TABLE IF NOT EXISTS user_identities (
    identity TEXT PRIMARY KEY,
    user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS categories (
    seq     BIGSERIAL,
    id      TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name    TEXT NOT NULL,
    UNIQUE (user_id, id)
);

CREATE TABLE IF NOT EXISTS accounts (
    seq             BIGSERIAL,
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    bank            TEXT NOT NULL,
    current_balance BIGINT NOT NULL,
    UNIQUE (user_id, id)
);

CREATE TABLE IF NOT EXISTS cards (
    seq             BIGSERIAL,
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    brand           TEXT NOT NULL,
    limit_amount    BIGINT NOT NULL CHECK (limit_amount >= 0),
    available_limit BIGINT NOT NULL,
    closing_day     BIGINT NOT NULL CHECK (closing_day BETWEEN 1 AND 31),
    due_day         BIGINT NOT NULL CHECK (due_day BETWEEN 1 AND 31)
);

CREATE TABLE IF NOT EXISTS loans (
    seq                    BIGSERIAL,
    id                     TEXT PRIMARY KEY,
    user_id                TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name                   TEXT NOT NULL,
    institution            TEXT NOT NULL,
    remaining_balance      BIGINT NOT NULL CHECK (remaining_balance >= 0),
    monthly_installment    BIGINT NOT NULL CHECK (monthly_installment >= 0),
    remaining_installments BIGINT NOT NULL CHECK (remaining_installments >= 0)
);

CREATE TABLE IF NOT EXISTS subscriptions (
    seq         BIGSERIAL,
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    amount      BIGINT NOT NULL CHECK (amount >= 0),
    billing_day BIGINT NOT NULL CHECK (billing_day BETWEEN 1 AND 31),
    active      BOOLEAN NOT NULL
);

CREATE TABLE IF NOT EXISTS budgets (
    seq             BIGSERIAL,
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    month           BIGINT NOT NULL CHECK (month BETWEEN 1 AND 12),
    year            BIGINT NOT NULL,
    planned_income  BIGINT NOT NULL,
    planned_expense BIGINT NOT NULL,
    UNIQUE (user_id, month, year)
);

-- As chaves compostas impedem usar conta ou categoria de outro usuario.
CREATE TABLE IF NOT EXISTS transactions (
    seq                  BIGSERIAL,
    id                   TEXT PRIMARY KEY,
    user_id              TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    description          TEXT NOT NULL,
    amount               BIGINT NOT NULL CHECK (amount >= 0),
    type                 TEXT NOT NULL CHECK (type IN ('INCOME', 'EXPENSE')),
    category_id          TEXT NOT NULL,
    date                 DATE NOT NULL,
    account_id           TEXT,
    paid_kind            TEXT,
    paid_id              TEXT,
    debt_reduced         BIGINT,
    installments_reduced BIGINT,
    limit_restored       BIGINT,
    FOREIGN KEY (user_id, category_id) REFERENCES categories (user_id, id),
    FOREIGN KEY (user_id, account_id) REFERENCES accounts (user_id, id)
);

CREATE INDEX IF NOT EXISTS transactions_usuario_data ON transactions (user_id, date);
