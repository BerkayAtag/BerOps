# BerOps — Mimari

Bu belge BerOps'in bileşenlerini, aralarındaki iletişimi, güvenlik modelini ve veritabanı şemasını özetler. Ayrıntılı kararlar ve varsayımlar için [varsayimlar.md](varsayimlar.md) dosyasına bakın.

## 1. Bileşenler

```
                        ┌──────────────────────────────┐
   Tarayıcı (Konsol) ──▶│  BerOps Server               │
   HTTPS :8443          │  ├─ Konsol API + statik UI   │
                        │  ├─ Ajan API (mTLS) :52311   │
                        │  ├─ İç CA (PKI)              │
                        │  ├─ Zamanlayıcı / iş kuyruğu │
                        │  ├─ CVE senkronizasyonu      │
                        │  └─ Paket deposu             │
                        └──────┬───────────────┬───────┘
                               │ PostgreSQL    │ mTLS
                               ▼               ▼
                        ┌────────────┐   ┌───────────────┐
                        │ PostgreSQL │   │ BerOps Relay  │ (opsiyonel, şube)
                        └────────────┘   │ önbellekli    │
                                         │ dağıtım       │
                                         └──────┬────────┘
                                                │ mTLS
                               ┌────────────────┼────────────────┐
                               ▼                ▼                ▼
                         BerOps Agent    BerOps Agent     BerOps Agent
                          (Windows)        (macOS)         (Windows)
```

| Bileşen | Dil / Teknoloji | Görev |
|---|---|---|
| **BerOps Server** (`server/`) | Go, `net/http`, PostgreSQL (pgx) | Merkezi API, kimlik doğrulama, RBAC, iç CA, ajan kaydı, iş kuyruğu, CVE motoru, paket deposu, raporlama |
| **BerOps Relay** (`relay/`) | Go | Şube/segment için önbellekleyen dağıtım noktası; ajan TLS'ini sonlandırır, ajan kimliğini sunucuya iletir, paketleri SHA-256 ile doğrulayıp önbelleğe alır |
| **BerOps Agent** (`agent/`) | Go, tek binary | Envanter, yama tespiti, iş yürütme, heartbeat. Windows servisi / macOS `launchd` daemon'ı |
| **BerOps Console** (`console/`) | React + TypeScript + Vite | Tarayıcı tabanlı yönetim arayüzü |
| **Tanıtım sayfası** (`landing/`) | Statik HTML/CSS | GitHub Pages (Aşama 8) |
| **Ortak kod** (`shared/`) | Go | Ajan ↔ sunucu protokol tipleri, sürüm bilgisi |
| **Tasarım token'ları** (`design/`) | CSS | Konsol ve tanıtım sayfasının ortak renk/ölçü değişkenleri |

### Teknoloji seçimi gerekçeleri

- **Go (ajan, sunucu, relay):** Tek statik binary, çapraz derleme (Windows/macOS, amd64/arm64), düşük bellek, güçlü standart TLS kütüphanesi. Sunucu ile ajan aynı dilde olduğu için protokol tipleri (`shared/protocol`) paylaşılır.
- **Standart `net/http` yönlendirici:** Go 1.22+ ile metot ve yol parametresi desteği geldiği için harici router bağımlılığı yok.
- **PostgreSQL 14+:** `gen_random_uuid()`, JSONB, dizi tipleri ve güvenilir transaction desteği.
- **Kendi migration çalıştırıcısı:** Gömülü (`embed`) SQL dosyaları, `pg_advisory_lock` ile eşzamanlı çalışmaya karşı korumalı. Harici bağımlılık gerektirmez.

## 2. Portlar

| Port | Dinleyen | Amaç | Kimlik doğrulama |
|---|---|---|---|
| `8443/tcp` | Server | Konsol (UI + `/api/v1`) | Oturum çerezi + CSRF token |
| `52311/tcp` | Server, Relay | Ajan API (`/agent/v1`) | mTLS (kayıt hariç) |
| `52311/udp` | Agent | Uyandırma bildirimi (Aşama 4) | İmzalı paket |

## 3. Güvenlik modeli

### 3.1 İç sertifika otoritesi (CA)

Sunucu ilk açılışta `data_dir/pki/` altında ECDSA P-256 bir kök CA üretir (10 yıl). Bu CA:

- Ajan API'sinin TLS sertifikasını imzalar (her açılışta yeniden üretilir, CA zinciriyle birlikte sunulur).
- Her ajan için istemci sertifikası imzalar (`CN = ajan UUID`, `ExtKeyUsage = ClientAuth`, 1 yıl).
- Konsol için ayrı bir sertifika verilmezse konsol sertifikasını da imzalar.

CA'nın SHA-256 parmak izi (`sha256:<hex>`) **kurulum parametresi** olarak ajana verilir. Ajan ilk bağlantıda sunucunun sunduğu zincirde bu parmak izine sahip CA'yı arar ve sunucu sertifikasını o CA'ya göre doğrular. Böylece ajan, önceden CA dosyası dağıtılmadan güvenli şekilde kaydolur (kubeadm "discovery token CA hash" yaklaşımı).

### 3.2 Ajan kaydı (enrollment)

```
Ajan                                         Sunucu (:52311)
 │ 1. ECDSA anahtar çifti üret (yerel, 0600)
 │ 2. TLS el sıkışma ─────────────────────────▶ zincir: [sunucu sert., CA]
 │ 3. CA parmak izini pin ile karşılaştır
 │ 4. POST /agent/v1/enroll
 │    { kayıt anahtarı, CSR, host bilgisi } ──▶ 5. Anahtarı doğrula (hash, süre,
 │                                              kullanım sayısı, iptal)
 │                                           6. CSR imzasını doğrula, CN'yi
 │                                              yeni ajan UUID'si ile değiştir
 │                                           7. machines kaydı (active / pending)
 │ ◀────────────── { ajan ID, sertifika, CA }   8. Audit log
 │ 9. Sertifikayı ve CA'yı kaydet, kayıt anahtarını yapılandırmadan sil
 │
 │ POST /agent/v1/heartbeat (mTLS) ──────────▶ CN → ajan ID, seri no. eşleşmesi,
 │ ◀────────────── { durum, sonraki aralık }    durum kontrolü, last_seen güncelle
```

- Kayıt anahtarları veritabanında yalnızca **SHA-256 özeti** olarak tutulur; düz metin yalnızca oluşturulduğu anda bir kez gösterilir.
- Anahtar "yönetici onayı gerektirir" olarak işaretlenmişse makine `pending` durumunda kaydolur. Heartbeat kabul edilir ancak onaylanana kadar iş gönderilmez.
- Sunucu, heartbeat'te sunulan sertifikanın seri numarasını makine kaydındaki seri ile karşılaştırır. Reddedilen/iptal edilen makinelerin sertifikası CRL gerekmeden geçersiz olur.

### 3.3 Konsol kimlik doğrulama

- Yerel kullanıcılar (kurtarma admin dahil) **Argon2id** ile özetlenmiş parola kullanır. AD kullanıcıları Aşama 5'te LDAPS ile doğrulanır.
- Oturum: 256 bit rastgele token, `__Host-ber_session` çerezi (`HttpOnly`, `Secure`, `SameSite=Strict`). Veritabanında yalnızca token'ın SHA-256 özeti saklanır.
- Boşta kalma zaman aşımı (varsayılan 30 dk) ve mutlak oturum süresi (varsayılan 12 saat).
- CSRF: Durum değiştiren her istek, oturuma bağlı `X-CSRF-Token` başlığını taşımalıdır. Ayrıca JSON gövdeli isteklerde `Content-Type: application/json` zorunludur.
- Giriş denemeleri IP ve kullanıcı adı bazında sınırlandırılır (varsayılan 15 dakikada 5 başarısız deneme).
- Güvenlik başlıkları: CSP (`default-src 'self'`), HSTS, `X-Content-Type-Options`, `Referrer-Policy`, `frame-ancestors 'none'`.

### 3.4 Yetkilendirme (RBAC)

İzinler granülerdir (`machines.read`, `actions.run_command`, `remote.registry.write` …) ve **her API uç noktasında sunucu tarafında** kontrol edilir. Roller izin kümeleridir; teknisyen ve salt okunur kullanıcılar OU kapsamıyla sınırlandırılabilir. Active Directory kullanıcılarının rolü ve kapsamı grup eşlemelerinden gelir. Ayrıntı: [roller-ve-yetkiler.md](roller-ve-yetkiler.md), [ad-entegrasyonu.md](ad-entegrasyonu.md).

### 3.5 Aksiyon imzası (Aşama 4)

Sunucunun CA'dan ayrı bir **aksiyon imza anahtarı** (Ed25519, `data_dir/pki/action-signing.key`) vardır. Her aksiyon oluşturulurken hedef makine başına bir iş tanımı (`protocol.Job`) üretilir ve imzalanır. İş tanımı şunları içerir:

- aksiyon kimliği ve hedef makine kimliği
- geçerlilik sonu ve zaman aşımı
- kabuk ve komut
- başarı kodları
- paket dağıtımında dosyanın adı, boyutu ve SHA-256 özeti

İmzalı tanım veritabanına yazılır ve ajana olduğu gibi verilir. Bu yüzden veritabanına erişen bir saldırgan, anahtar olmadan ajanlara çalıştırılabilir iş ekleyemez.

Ajan, imza anahtarının açık kısmını kayıtta (veya Aşama 4'ten önce kaydolduysa ilk heartbeat'te) **sabitler**. Bir işi çalıştırmadan önce şunları denetler:

1. İmza sabitlenen anahtarla doğrulanmalı. Anahtar sonradan değişirse yeni işler reddedilir.
2. İş tanımındaki makine kimliği ajanın kendi kimliği olmalı.
3. İşin geçerlilik süresi dolmamış olmalı.
4. Paket varsa, indirilen dosyanın boyutu ve SHA-256 özeti tanımdakiyle aynı olmalı.

Çalıştırılan işler ajan günlüğüne (`jobs/journal.json`) yazılır. Aynı iş tekrar gönderilirse yeniden çalıştırılmaz.

```
 konsol ──POST /api/v1/actions──▶ sunucu: izin (paket/komut) → denetim kaydı (yazılamazsa red) → hedef başına imza
 ajan ◀──heartbeat {pending_jobs}── sunucu
 ajan ──GET /agent/v1/jobs──▶ imzalı işler ──▶ doğrula → indir (hız sınırlı, Range) → SHA-256 → çalıştır
 ajan ──POST /agent/v1/jobs/{id}/status──▶ downloading / running / succeeded / failed (+ çıkış kodu, çıktı)
```

Ayrıntılar: [dagitim.md](dagitim.md).

## 4. İçerik modeli: BerOps Fix

BigFix Fixlet kavramının karşılığıdır.

```yaml
id: ber-fix-chrome-130.0.6723.92-win
title: Google Chrome 130.0.6723.92 güncellemesi
platform: windows
vendor: Google
severity: critical
cves: [CVE-2024-10487, CVE-2024-10488]
restart_required: false
relevance:            # hangi makinede gerekli
  all:
    - app_installed: { name_regex: "^Google Chrome$" }
    - app_version_lt: { name_regex: "^Google Chrome$", version: "130.0.6723.92" }
action:
  files:
    - name: googlechromestandaloneenterprise64.msi
      sha256: "…"
  command: msiexec /i googlechromestandaloneenterprise64.msi /qn /norestart
  shell: cmd
  timeout: 30m
success:              # kurulum sonrası yeniden değerlendirme
  all:
    - app_version_gte: { name_regex: "^Google Chrome$", version: "130.0.6723.92" }
```

Uygunluk kuralları sunucuda envantere karşı değerlendirilir (merkezi değerlendirme). Ajan, başarı kriterini kurulumdan sonra yerel envanteri yeniden toplayarak doğrular. Ayrıntılı kural dili Aşama 3–4'te tanımlanır.

## 5. Ajan çalışma modeli

- **Heartbeat:** Varsayılan 60 sn, ±%10 rastgele sapma (jitter). Hata durumunda üstel geri çekilme (en fazla 15 dk).
- **Tam envanter:** Varsayılan 24 saatte bir, jitter ile. Arada yalnızca değişiklik (delta) gönderilir (Aşama 2).
- **Kaynak kısıtlama:** Taramalar düşük öncelikte. Windows'ta `BELOW_NORMAL`/`IDLE` öncelik ve Job Object CPU sınırı, macOS'ta `nice` + `taskpolicy -b` (Aşama 2).
- **Veri dizini:**
  - Windows: `%ProgramData%\BerOps\Agent`
  - macOS: `/Library/Application Support/BerOps/Agent`
- **Loglar:** `<veri dizini>/logs/agent.log`, 10 MB × 5 dosya döngüsel.

### 5.1 Envanter akışı (Aşama 2)

```
 Zamanlayıcı (scanner)                         Sunucu
 ├─ tam tarama (24 sa ± %10)  ─┐
 ├─ değişiklik taraması (4 sa) ─┼─▶ Collect ─▶ önbellek (bölüm + SHA-256)
 └─ konsol isteği / tam istek ─┘                 │
                                                 ▼
             yalnızca özeti değişen bölümler ─▶ POST /agent/v1/inventory (gzip, mTLS)
                                                 │
 heartbeat { inventory_hashes } ───────────────▶ özet karşılaştırma
            ◀── { settings, request_full_inventory, scan_requested_at }
```

| Bölüm | Windows | macOS |
|---|---|---|
| İşletim sistemi | Kayıt defteri (`CurrentVersion`, UBR), CIM (donanım, etki alanı, son açılış), GP durumu (AD DN), bekleyen yeniden başlatma anahtarları | `sw_vers`, `sysctl`, `ioreg` (seri no.) |
| Kurulu yamalar | `Win32_QuickFixEngineering` | `InstallHistory.plist` |
| Eksik yamalar | Windows Update Agent (`IUpdateSearcher`), çevrimiçi veya `wsusscn2.cab` ile çevrimdışı | `softwareupdate --list` |
| Uygulamalar | Uninstall anahtarları (HKLM 64/32, HKU), MSI, AppX | `.app` paketleri (`Info.plist`), pkg makbuzları, Homebrew |

### 5.2 CVE motoru (Aşama 3)

```
 KEV · EPSS · MSRC · NVD ──▶ cve.Syncer (24 sa, artımlı) ──▶ cves, cve_cpe_matches, msrc_remediations, kev, epss
                                                                 │
 envanter geldi ─▶ vuln.Engine kuyruğu ─▶ cve.Correlate ◀────────┘
                     (eşitleme / kural değişikliği sonrası tüm filo)
                         │  Windows: yapı < MSRC FixedBuild, eksik KB → CVE
                         │  macOS:   sürüm ∈ NVD apple:macos aralığı
                         │  Uygulama: sözlük → CPE → sürüm ∈ NVD aralığı
                         ▼
               machine_vulnerabilities (+ risk) ─▶ machine_risk, compliance_snapshots
```

Ayrıntılar, risk formülü ve çevrimdışı mod: [cve.md](cve.md).

### 5.3 Uzaktan yönetim (Aşama 6)

```
 konsol ──POST …/remote/session──▶ sunucu (oturum: 10 dk)
 ajan ◀──heartbeat {remote, remote_until}──
 ajan ──GET /agent/v1/remote/poll (≤25 sn)──▶ bekler
 konsol ──POST …/remote/call {op}──▶ imzala → kuyruk ──▶ ajan: doğrula + bayrak → çalıştır
 ajan ──POST /agent/v1/remote/{id}/result──▶ sunucu ──▶ konsol (≤40 sn)
```

Ayrıntılar: [uzaktan-yonetim.md](uzaktan-yonetim.md).

### 5.4 Canlı terminal ve uyandırma (Aşama 12)

```
 ajan ──GET /agent/v1/wake (≤4 dk)──▶ bekler ◀── iş veya oturum oluşunca 200 → ajan hemen heartbeat gönderir
 konsol ──POST …/terminal {shell}──▶ imzala → kuyruk ──▶ ajan: ConPTY / pty içinde kabuk
 konsol ──POST …/input {data}─────▶ imzala → kuyruk ──▶ kabuğa yaz (geliş sırasıyla)
 ajan ──POST /agent/v1/remote/terminal/{sid}/output {seq, data}──▶ sunucu ──▶ konsol (uzun yoklama)
```

Ajanda gelen port açılmaz; WebSocket kullanılmaz (vekil sunucularla uyum için). Parçalar sıra numarası taşır; kopan istek yinelenirse çıktı çoğalmaz.

### 5.5 Katalog ve iyileştirme (Aşama 13)

```
 winget-pkgs + Homebrew Cask ─(GitHub Actions, günde 2)─▶ katalog.json.gz ─(12 saatte bir)─▶ sunucu
 envanter × katalog ─▶ ihtiyaç listesi ─(politika veya "Düzelt")─▶ üreticiden indir → SHA-256 → kütüphane → imzalı aksiyon
```

Ayrıntılar: [katalog-ve-iyilestirme.md](katalog-ve-iyilestirme.md).

### 5.6 Gönderim pencereleri, BerAI ve sunucu açılışı (1.8.0)

- **Konsol:** Aksiyon ve paket gönderimi, sayfaların üzerindeki pencerelerde yapılır (en çok 5). Taslaklar yalnız tarayıcı belleğindedir; sayfa yenilenirse kaybolur.
- **BerAI** (`server/internal/assistant/`): İstek süzgeci → gömülü komut kataloğu ve ürün rehberinde geri getirim → gerekirse yerel model → çıktı denetimi (değiştirici komut uyarısı, sözdizimi uyarısı). Hiçbir komut çalıştırılmaz.
- **Açılış:** Sunucu, geçici veritabanı hatalarında PostgreSQL'i artan aralıklarla bekler (en çok 15 dakika), ardından migration'ları uygular. Kalıcı hatada hemen durur.

## 6. Veritabanı şeması

Şema aşamalarla genişler. Her aşama yeni numaralı migration ekler (`server/internal/store/migrations/`).

### Aşama 1 (bu sürüm)

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `schema_migrations` | Uygulanan migration'lar | `version`, `applied_at` |
| `users` | Konsol kullanıcıları (yerel + AD) | `username` (küçük harf benzersiz), `source`, `password_hash`, `role`, `is_recovery`, `totp_secret_enc`, `disabled` |
| `sessions` | Konsol oturumları | `token_hash` (PK), `user_id`, `csrf_token`, `last_seen_at`, `expires_at` |
| `registration_keys` | Ajan kayıt anahtarları | `key_hash` (benzersiz), `key_prefix`, `require_approval`, `max_uses`, `use_count`, `expires_at`, `revoked_at` |
| `machines` | Kayıtlı ajanlar / makineler | `id` (= ajan ID), `hostname`, `status`, `os_*`, `agent_version`, `cert_serial`, `cert_fingerprint`, `last_seen_at` |
| `audit_log` | Değiştirilemez denetim kaydı | `occurred_at`, `actor_*`, `action`, `target_*`, `params` (JSONB), `result`; UPDATE/DELETE/TRUNCATE trigger ile engelli |

### Aşama 2

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `machine_inventory` | Makine başına envanter özeti ve sayaçlar | `os` (JSONB), `hashes` (bölüm özetleri), `last_full_at`, `missing_scan_source`, `missing_count`, `missing_critical_count`, `app_count`, `reboot_pending` |
| `installed_patches` | Kurulu yamalar | `(machine_id, patch_id)` PK, `installed_on`, `source` |
| `missing_patches` | Eksik güncellemeler | `(machine_id, update_id)` PK, `kb`, `classification`, `severity`, `cves` (GIN indeksli), `reboot_required` |
| `installed_apps` | Üçüncü parti uygulamalar | `name`, `version`, `publisher`, `source`, `identifier`, `scope` |
| `agent_settings` | Filo geneli ajan ayarları (tek satır) | `settings` (JSONB) |
| `machines` (ek) | Konsoldan istenen tarama | `scan_requested_at` |

### Aşama 3

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `cves` | CVE kayıtları (NVD + MSRC) | `id`, `source`, `title`, `description`, `cvss_score`, `cvss_vector`, `severity`, `cwes`, `msrc_exploited` |
| `cve_cpe_matches` | NVD savunmasız ürün aralıkları | `(vendor, product)` indeksli, `version`, `version_start_*`, `version_end_*` |
| `msrc_remediations` | Windows düzeltmeleri | `cve_id`, `kb`, `build_family`, `fixed_build`, `severity` |
| `kev`, `epss` | CISA KEV ve FIRST EPSS | `date_added`, `due_date`, `ransomware` / `score`, `percentile` |
| `feed_status` | Kaynak eşitleme durumu | `last_success_at`, `last_error`, `state` (artımlı eşitleme imleci) |
| `app_cpe_rules` | Özel uygulama → CPE kuralları | `name_pattern`, `publisher_pattern`, `identifier_pattern`, `vendor`, `product` |
| `machine_vulnerabilities` | Makine × CVE bulguları | `sources`, `refs`, `fixed_by`, `risk_score`, `first_seen_at` |
| `machine_risk` | Makine risk özeti | `vuln_count`, `critical_count`, `kev_count`, `max_risk` |
| `compliance_snapshots` | Günlük uyumluluk özeti | `day`, `fully_patched`, `kev_machines`, `avg_risk` |

### Aşama 4

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `packages` | Paket kütüphanesi (dosya `data_dir/packages/<sha256>`) | `name`, `version`, `platform`, `installer`, `install_command`, `shell`, `success_codes`, `detect_name`, `file_sha256`, `deleted_at` |
| `actions` | Paket dağıtımı ve komut aksiyonları | `kind`, `package_id`, `command`, `timeout_seconds`, `bandwidth_kbps`, `status` (`pending_approval` / `active` / `completed` …), `expires_at`, `approved_by` |
| `action_targets` | Hedef başına imzalı iş ve sonuç | `payload`, `signature`, `status`, `exit_code`, `stdout`, `stderr`, `error` |
| `transfer_settings` | Aktarım ayarları (tek satır) | `per_client_kbps` (varsayılan 10 000), `max_upload_mb`, `command_approval`, `default_expiry_hours` |

### Aşama 5

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `users` (ek) | OU kapsamı ve AD bilgisi | `scope_ous`, `ad_dn`, `email` |
| `ad_settings` | AD bağlantısı (tek satır) | `url` (ldaps), `base_dn`, `bind_dn`, `bind_password_enc` (AES-GCM), `user_attr`, `ca_cert_pem` |
| `ad_group_roles` | Grup → rol eşlemeleri | `group_dn` (benzersiz), `role`, `scope_ous` |

### Aşama 6

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `remote_settings` | Genel ana anahtar (tek satır) | `enabled`, `session_minutes` |
| `machine_remote` | Makine başına açık özellikler | `performance`, `services`, `registry_read`, `registry_write` |

Kayıt defteri değişikliklerinin önceki değerleri denetim kaydında tutulur.

### Aşama 7 — Gelişmiş dağıtım

| Tablo | Amaç | Önemli alanlar |
|---|---|---|
| `relays` | Relay kayıtları | `name`, `hostnames`, `cert_serial`, `cert_expires_at`, `last_seen_at`, `revoked_at` |
| `maintenance_windows` | Bakım pencereleri | `weekdays`, `start_minute`, `duration_minutes`, `timezone`, `scope_ous`, `enabled` |
| `notification_channels` | E-posta / webhook kanalları | `kind`, `config` (jsonb), `secret_enc`, `events`, `last_sent_at`, `last_error` |
| `notification_events` | Gönderilen olayların tekilleştirilmesi | `event`, `dedupe_key` (benzersiz), `payload` |
| `report_schedules` | Zamanlanmış raporlar | `report`, `format`, `lang`, `weekday`, `hour`, `timezone`, `channel_id` |

`actions` tablosuna `respect_windows`, `rollout` (jsonb) ve `paused_reason`; `action_targets` tablosuna `stage` ve `released` eklendi. Ajan yalnızca `released` hedeflerin işlerini alır.

Ayrıntılar: [gelismis-dagitim.md](gelismis-dagitim.md).

### Aşama 8 — Yama dağıtımı ve paketleme

`actions.kind` değerine `deploy_patch` eklendi; `actions.patches` (text[]) kurulan güncelleme kimliklerini tutar. Filo geneli yama listesi `missing_patches` tablosundan güncelleme başına gruplanarak üretilir; ek tablo yoktur.

Kurulum paketleri: Windows için WiX v5 MSI'lar (`installers/windows/`, `berops-server setup` ile ilk kurulum), macOS için `pkgbuild`/`productbuild` paketi (`installers/macos/`), Linux için Docker imajı (`deploy/Dockerfile`, `deploy/docker-compose.yml`). Sunucu ve ajan Windows'ta SCM servisi olarak çalışır (`shared/service`).

### Aşama 9 — Tamamlamalar

Migration `000009`:

- `actions.kind` değerine `restart` ve `collect_logs` eklendi.
- `actions.not_before` (zamanlanmış başlatma) ve `action_targets.reboot_required` (3010/1641) eklendi.
- `api_keys` tablosu eklendi (dış sistemler; yalnızca özet, rol ve OU kapsamı).

### Aşama 10 — Gruplar, yeniden deneme, hız profilleri

Migration `000010`:

- `machine_groups` (statik / dinamik; dinamikte `rule` jsonb), `machine_group_members` ve `machine_tags` tabloları eklendi.
- `berops_version_key(text) numeric[]` işlevi sürümleri sayı dizisine çevirir; kural koşullarındaki sürüm karşılaştırmaları bunu kullanır.
- `actions.retry_count`, `actions.retry_delay_minutes`; `action_targets.attempts`, `action_targets.next_attempt_at` eklendi. Başarısız hedef `pending` durumuna döner ve `next_attempt_at` gelene kadar ajana verilmez. Sunucu işi `attempt` alanıyla yeniden imzalar; ajan günlüğünde anahtar `kimlik#deneme` olur.
- `transfer_settings.total_kbps` ve `transfer_settings.profiles` (jsonb) eklendi.

### Aşama 12 — Canlı terminal

Migration `000012`: `machine_remote.terminal`, `remote_settings.terminal_all` ve `terminal_sessions` (oturum kaydı ve ekran çıktısı).

### Aşama 13 — Katalog ve otomatik iyileştirme

Migration `000013`:

- `packages.catalog_id`, `catalog_variant`, `source_url`: paketin katalogdaki kaynağı.
- `package_builds`: hazırlanma kuyruğu ve hata durumu. `deploy_requests`: paketi hazırlanınca aksiyona dönüşecek istekler.
- `remediation_policies` ve `actions.remediation_id`.

## 7. Klasör yapısı

```
agent/                 Ajan (cmd/berops-agent, cmd/berops-agentsim, internal/…)
server/                Sunucu (cmd/berops-server, internal/…, api/openapi.yaml)
relay/                 Relay (cmd/berops-relay, relay/)
shared/                Ortak Go paketleri (protocol, service, tlspin, version)
console/               React + TS + Vite konsol
design/                Ortak tasarım token'ları (tokens.css)
landing/               Tanıtım sayfası (GitHub Pages)
installers/windows/    WiX MSI kaynakları, derleme ve doğrulama betikleri
installers/macos/      pkg, launchd plist, PPPC profili, kaldırma betiği
deploy/                Sunucu Docker imajı, Docker Compose ve geliştirme ortamı
docs/                  Türkçe dokümantasyon
.github/workflows/     CI/CD
```

Go kodu kökte tek bir modüldür (`go.mod`). Ajan binary'si yalnızca kullandığı paketleri derlediği için sunucu bağımlılıkları ajan boyutunu etkilemez.
