ALTER TABLE actions DROP CONSTRAINT actions_kind_check;
ALTER TABLE actions ADD CONSTRAINT actions_kind_check CHECK (kind IN ('deploy_package','run_command','deploy_patch','restart','collect_logs','update_agent','notice'));
ALTER TABLE actions ADD COLUMN prompt jsonb;
