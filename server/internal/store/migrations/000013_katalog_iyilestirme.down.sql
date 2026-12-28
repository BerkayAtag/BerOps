DROP INDEX actions_package_idx;
ALTER TABLE actions DROP COLUMN remediation_id;
DROP TABLE remediation_policies;
DROP TABLE deploy_requests;
DROP TABLE package_builds;
ALTER TABLE packages DROP COLUMN source_url;
ALTER TABLE packages DROP COLUMN catalog_variant;
ALTER TABLE packages DROP COLUMN catalog_id;
