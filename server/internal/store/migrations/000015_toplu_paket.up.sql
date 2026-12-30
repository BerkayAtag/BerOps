ALTER TABLE actions ADD COLUMN bundle_id uuid,
 ADD COLUMN bundle_position smallint NOT NULL DEFAULT 0,
 ADD COLUMN continue_on_error boolean NOT NULL DEFAULT false,
 ADD CONSTRAINT bundle_step_valid CHECK ((bundle_id IS NULL AND bundle_position=0) OR (bundle_id IS NOT NULL AND bundle_position BETWEEN 1 AND 20));
CREATE UNIQUE INDEX actions_bundle_order ON actions(bundle_id,bundle_position) WHERE bundle_id IS NOT NULL;
