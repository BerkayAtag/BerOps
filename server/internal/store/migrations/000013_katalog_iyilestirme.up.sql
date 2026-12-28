-- Aşama 13: hazır paket kataloğundan otomatik paket hazırlama ve sürekli açık kapatma.
ALTER TABLE packages ADD COLUMN catalog_id text NOT NULL DEFAULT '';
ALTER TABLE packages ADD COLUMN catalog_variant text NOT NULL DEFAULT '';
ALTER TABLE packages ADD COLUMN source_url text NOT NULL DEFAULT '';
CREATE INDEX packages_catalog_idx ON packages (catalog_id) WHERE catalog_id <> '';
COMMENT ON COLUMN packages.catalog_id IS 'Katalogdan hazırlandıysa kaynağı: winget:<kimlik>, cask:<ad> veya msu:<UpdateID>';

CREATE TABLE package_builds (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    catalog_id      text        NOT NULL,
    version         text        NOT NULL,
    variant         text        NOT NULL DEFAULT '',
    name            text        NOT NULL,
    platform        text        NOT NULL CHECK (platform IN ('windows', 'darwin')),
    status          text        NOT NULL CHECK (status IN ('queued', 'running', 'ready', 'failed')),
    error           text        NOT NULL DEFAULT '',
    permanent       boolean     NOT NULL DEFAULT false,
    package_id      uuid        REFERENCES packages (id) ON DELETE SET NULL,
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz,
    requested_by    text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (catalog_id, version, variant)
);
CREATE INDEX package_builds_status_idx ON package_builds (status);
COMMENT ON TABLE package_builds IS 'Sunucunun satıcıdan indirip kütüphaneye eklediği paketlerin hazırlanma durumu';
COMMENT ON COLUMN package_builds.permanent IS 'Yeniden denemenin sonucu değiştirmeyeceği hata (ör. katalogda dosya yok)';

CREATE TABLE deploy_requests (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    catalog_id  text        NOT NULL,
    name        text        NOT NULL,
    status      text        NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'done', 'failed')),
    error       text        NOT NULL DEFAULT '',
    request     jsonb       NOT NULL,
    action_ids  uuid[]      NOT NULL DEFAULT '{}',
    user_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    username    text        NOT NULL DEFAULT '',
    source_ip   text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX deploy_requests_waiting_idx ON deploy_requests (created_at) WHERE status = 'waiting';
COMMENT ON TABLE deploy_requests IS 'Paketi hazırlandıktan sonra aksiyona dönüşecek katalog dağıtımları';

CREATE TABLE remediation_policies (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text        NOT NULL,
    enabled     boolean     NOT NULL DEFAULT false,
    rules       jsonb       NOT NULL,
    created_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    last_run_at timestamptz,
    last_result text        NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX remediation_policies_name_idx ON remediation_policies (lower(name));
COMMENT ON TABLE remediation_policies IS 'Otomatik iyileştirme politikaları; kapalı politika hiçbir makineye işlem göndermez';

ALTER TABLE actions ADD COLUMN remediation_id uuid REFERENCES remediation_policies (id) ON DELETE SET NULL;
CREATE INDEX actions_remediation_idx ON actions (remediation_id, created_at DESC) WHERE remediation_id IS NOT NULL;
CREATE INDEX actions_package_idx ON actions (package_id) WHERE package_id IS NOT NULL;

-- Hazır politika: yönetici tek tıkla açabilsin diye kapalı olarak gelir.
INSERT INTO remediation_policies (name, enabled, rules) VALUES ('Kritik açıkları otomatik kapat', false,
    '{"mode": "auto", "apps": true, "os_patches": true, "trigger": "vulnerable", "min_risk": 40, "platforms": ["windows", "darwin"],
      "group_ids": [], "exclude": [], "respect_windows": true, "pilot_percent": 10, "pilot_hours": 24, "min_success_percent": 90}');
