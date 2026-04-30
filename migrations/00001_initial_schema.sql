-- +goose Up

CREATE TABLE balances (
    user_id     BIGINT         NOT NULL PRIMARY KEY,
    amount      DECIMAL(18, 2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    reserved    DECIMAL(18, 2) NOT NULL DEFAULT 0 CHECK (reserved >= 0),
    updated_at  TIMESTAMP      NOT NULL DEFAULT NOW()
);

CREATE TABLE reservations (
    id          BIGSERIAL      PRIMARY KEY,
    user_id     BIGINT         NOT NULL,
    service_id  BIGINT         NOT NULL,
    order_id    BIGINT         NOT NULL,
    amount      DECIMAL(18, 2) NOT NULL CHECK (amount > 0),
    status      VARCHAR(16)    NOT NULL DEFAULT 'active',
    created_at  TIMESTAMP      NOT NULL DEFAULT NOW(),

    UNIQUE (service_id, order_id),
    CONSTRAINT reservations_status_check CHECK (status IN ('active', 'confirmed', 'cancelled'))
);

CREATE TABLE transactions (
    id          BIGSERIAL      PRIMARY KEY,
    user_id     BIGINT         NOT NULL,
    type        VARCHAR(16)    NOT NULL,
    amount      DECIMAL(18, 2) NOT NULL,
    description TEXT           NOT NULL DEFAULT '',
    service_id  BIGINT,
    order_id    BIGINT,
    created_at  TIMESTAMP      NOT NULL DEFAULT NOW(),

    CONSTRAINT transactions_type_check CHECK (type IN ('credit', 'reserve', 'confirm', 'cancel'))
);

CREATE INDEX idx_transactions_user_id ON transactions (user_id);
CREATE INDEX idx_reservations_user_id ON reservations (user_id);

-- +goose Down

DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS reservations;
DROP TABLE IF EXISTS balances;
