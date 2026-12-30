DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM actions WHERE bundle_id IS NOT NULL AND status NOT IN ('completed','cancelled','rejected')) THEN
 RAISE EXCEPTION 'Etkin toplu paketler varken geri alınamaz'; END IF;
END $$;
ALTER TABLE actions DROP COLUMN bundle_id, DROP COLUMN bundle_position, DROP COLUMN continue_on_error;
