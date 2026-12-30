-- Etkileşimli işler varsa eski sürüme sessizce dönmek kullanıcı onayını kaybettirir.
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM actions WHERE prompt IS NOT NULL OR kind='notice') THEN
  RAISE EXCEPTION 'Etkileşimli işler var. Önce yükseltme öncesi yedeği geri yükleyin.';
 END IF;
END $$;
ALTER TABLE actions DROP COLUMN prompt;
ALTER TABLE actions DROP CONSTRAINT actions_kind_check;
ALTER TABLE actions ADD CONSTRAINT actions_kind_check CHECK (kind IN ('deploy_package','run_command','deploy_patch','restart','collect_logs','update_agent'));
