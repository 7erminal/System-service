-- PROPOSAL ONLY. Not referenced by startup, ORM sync, CI, or a migration runner.
-- Do NOT apply until the operator has recorded/reviewed the preflight results.
-- Scope: branches and currencies. A user action creates a row in each, and their
-- creation/update failures are useful to investigate. Exclude lookup tables
-- (countries, status, actions, roles, permissions, role_permissions) and users.
-- The business owner must confirm table ownership and this scope before approval.
-- No indexes, ORM fields, PK/FK changes, or idempotency behavior are proposed.
-- Columns describe observability of an action, NOT identity/authorization/keys.
-- A separate approved persistence design would be needed to populate them;
-- this PR neither persists IDs nor decides whether an update overwrites them.

-- Read-only preflight (run on the target database and retain the results):
SELECT VERSION() AS server_version, @@version_comment AS distribution,
       DATABASE() AS schema_name, @@sql_mode AS sql_mode;
SELECT TABLE_NAME, ENGINE, ROW_FORMAT, TABLE_COLLATION, TABLE_ROWS AS estimated_rows,
       DATA_LENGTH, INDEX_LENGTH, DATA_FREE,
       DATA_LENGTH + INDEX_LENGTH AS allocated_bytes
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME IN ('branches', 'currencies');
SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, CHARACTER_SET_NAME, IS_NULLABLE
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME IN ('branches', 'currencies')
ORDER BY TABLE_NAME, ORDINAL_POSITION;
-- Exact counts may scan tables; run off-peak/on a suitable replica if large:
SELECT COUNT(*) AS exact_branch_rows FROM branches;
SELECT COUNT(*) AS exact_currency_rows FROM currencies;
-- With sufficient privileges: inspect long-running transactions and metadata
-- lock waiters using information_schema.innodb_trx and performance_schema.metadata_locks.
-- Also record replica lag, free disk, backup/restore validation, and DDL window.

-- Counts/size/engine/version are UNKNOWN: no target DB access was performed.
-- Three populated VARCHAR(64) columns consume at most 192 character bytes with
-- ASCII, or 768 with utf8mb4, plus variable-length/null/record overhead per row.
-- All NULL initially; actual on-disk cost depends on engine/row format/version.
-- Estimate growth using recorded row counts; a rebuilding ALTER can also require
-- a temporary table and extra space roughly comparable to table+indexes.

-- Apply order after approval:
-- 1. Rehearse on a production-sized staging copy using the exact server version.
-- 2. Back up and verify restore. Check locks/transactions/replicas/free disk.
-- 3. Apply to the SMALLER table first according to preflight results; observe
--    lock waits, errors, replica lag and latency, then apply the other table.
-- 4. Verify information_schema columns, row counts, and application operation.
-- 5. Deploy any separately reviewed ID-persistence change only after both ALTERs.
-- DDL is not transactionally rolled back across tables. Stop on partial failure;
-- do not blindly rerun an ALTER when some columns already exist.

-- Candidate ONLY for a verified MySQL/InnoDB release supporting this INSTANT ADD
-- COLUMN operation (version/row-format/table limitations matter). Specifying
-- INSTANT makes unsupported operations fail instead of silently rebuilding.
-- MariaDB and older MySQL require a separately reviewed plan; no automatic fallback.
-- Even INSTANT requires metadata locks and may wait behind long transactions.
-- Bound session lock_wait_timeout to the approved small operational limit.
-- Every statement below stays COMMENTED OUT until migration approval.

-- ALTER TABLE branches
--   ADD COLUMN observability_request_id VARCHAR(64) NULL,
--   ADD COLUMN trace_id VARCHAR(64) NULL,
--   ADD COLUMN session_id VARCHAR(64) NULL,
--   ALGORITHM=INSTANT;

-- ALTER TABLE currencies
--   ADD COLUMN observability_request_id VARCHAR(64) NULL,
--   ADD COLUMN trace_id VARCHAR(64) NULL,
--   ADD COLUMN session_id VARCHAR(64) NULL,
--   ALGORITHM=INSTANT;

-- Rollback preference: leave nullable, unused columns in place. Dropping them
-- loses observability data and can rebuild/lock tables; requires fresh approval.
