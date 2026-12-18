-- Filled lazily on the first spending query for each account.
CREATE TABLE IF NOT EXISTS spend_index (
 user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 revision BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS spend_items (
 user_id UUID NOT NULL REFERENCES spend_index(user_id) ON DELETE CASCADE,
 record_id TEXT NOT NULL,
 spent_on DATE NOT NULL,
 category TEXT NOT NULL,
 group_key TEXT NOT NULL,
 amount BIGINT NOT NULL CHECK(amount > 0),
 PRIMARY KEY(user_id,record_id)
);
CREATE INDEX IF NOT EXISTS spend_by_period ON spend_items(user_id,spent_on);
CREATE INDEX IF NOT EXISTS spend_by_group ON spend_items(user_id,group_key,spent_on);
CREATE TABLE IF NOT EXISTS spend_rules (
 user_id UUID NOT NULL REFERENCES spend_index(user_id) ON DELETE CASCADE,
 period TEXT NOT NULL CHECK(period IN ('day','week','month')),
 group_key TEXT NOT NULL,
 limit_vnd BIGINT NOT NULL CHECK(limit_vnd > 0),
 last_alert DATE,
 PRIMARY KEY(user_id,period,group_key)
);
