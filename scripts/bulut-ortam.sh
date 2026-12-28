#!/usr/bin/env bash
# Claude bulut ortamının kurulum betiği: test veritabanı ve bağımlılıklar.
# Ortam ayarlarındaki "Setup script" alanından çağrılır; yinelenmesi zararsızdır.
set -euo pipefail
cd "$(dirname "$0")/.."

if command -v pg_ctlcluster >/dev/null; then
  service postgresql start || true
  su postgres -c "psql -tAc \"SELECT 1 FROM pg_roles WHERE rolname='ber'\"" | grep -q 1 ||
    su postgres -c "psql -c \"CREATE ROLE ber LOGIN SUPERUSER PASSWORD 'ber'\""
else
  echo "PostgreSQL yok: veritabanı isteyen Go testleri atlanır." >&2
fi

go mod download || echo "Go modülleri indirilemedi; ortamın ağ iznini denetleyin." >&2
npm --prefix console ci --no-audit --no-fund
