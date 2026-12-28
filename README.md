<p align="center"><img src="console/public/favicon.svg" width="84" height="84" alt="BerOps logosu"></p>

<h1 align="center">BerOps</h1>

<p align="center"><b>Yamalar, açıklar, uygulamalar. Tek konsoldan.</b> Windows ve macOS · Ajan tabanlı · Açık kaynak</p>

<p align="center">
  <a href="https://github.com/BerkayAtag/BerOps/releases/latest/download/BerOps-Server-x64.msi"><b>Sunucu kurulumunu indir</b></a> ·
  <a href="https://berkayatag.github.io/BerOps/">Tanıtım sayfası</a> ·
  <a href="docs/kurulum-sunucu.md">Sunucu kurulumu</a> ·
  <a href="docs/kurulum-ajan-windows.md">Windows ajanı</a> ·
  <a href="docs/kurulum-ajan-macos.md">macOS ajanı</a> ·
  <a href="CHANGELOG.md">Sürüm geçmişi</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="landing/img/dashboard-tr-dark.webp">
  <img src="landing/img/dashboard-tr-light.webp" alt="BerOps gösterge paneli — demo verisi">
</picture>

Ajanlar eksik yamaları, üçüncü parti uygulamaları ve CVE'leri toplar. Siz riske göre önceliklendirir, imzalı ve kademeli dağıtımlarla kapatırsınız. Veriler kendi sunucunuzda kalır.

**1.4 ile gelenler:** canlı cmd/PowerShell/zsh terminali, 13.000'den fazla hazır paket, açıkları kendiliğinden kapatan politikalar ve parametresiz ajan kurulumu. Ayrıntılar: [sürüm notları](CHANGELOG.md#140--2026-12-28).

## Kurulum: İleri → Kur → Bitir

1. [BerOps-Server-x64.msi](https://github.com/BerkayAtag/BerOps/releases/latest/download/BerOps-Server-x64.msi) dosyasını Windows Server'da **yönetici olarak çalıştırın**. Linux için [Docker Compose](docs/kurulum-sunucu.md#docker-compose-linux).
2. **İleri:** PostgreSQL adresi, sunucu adı, isteğe bağlı TLS sertifikası ve ilk yönetici hesabı.
3. **Kur:** Servis, iç CA, güvenlik duvarı kuralları ve veritabanı şeması hazırlanır.
4. **Bitir:** `https://<sunucu>:8443` adresinde konsola girin.

**Ajan:** Konsolda **Makineler → Ajan kur** sayfasından MSI veya PKG dosyasını indirip makinede çalıştırın. Başka bir şey girmeniz gerekmez; aynı dosya Intune, SCCM, GPO, Jamf ile de dağıtılabilir.

## Ekranlar

| Yamalar | Kademeli yama dağıtımı |
|---|---|
| <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/patches-tr-dark.webp"><img src="landing/img/patches-tr-light.webp" alt="Filo genelinde eksik yamalar"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/rollout-tr-dark.webp"><img src="landing/img/rollout-tr-light.webp" alt="Kademeli yama dağıtımı ve aşama durumu"></picture> |
| **Otomatik iyileştirme** | **Hazır paketler** |
| <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/remediation-tr-dark.webp"><img src="landing/img/remediation-tr-light.webp" alt="Açıkları kapatacak güncellemeler ve politikalar"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/catalog-tr-dark.webp"><img src="landing/img/catalog-tr-light.webp" alt="Hazır paket kataloğu"></picture> |
| **Canlı terminal** | **Ajan kurulumu** |
| <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/terminal-tr-dark.webp"><img src="landing/img/terminal-tr-light.webp" alt="Tarayıcıda canlı terminal"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/agent-tr-dark.webp"><img src="landing/img/agent-tr-light.webp" alt="Tek dosyayla ajan kurulumu"></picture> |
| **Güvenlik açıkları** | **Makine detayı** |
| <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/vulnerabilities-tr-dark.webp"><img src="landing/img/vulnerabilities-tr-light.webp" alt="Riske göre sıralı güvenlik açıkları"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="landing/img/machine-tr-dark.webp"><img src="landing/img/machine-tr-light.webp" alt="Makine detayı: risk, envanter, yamalar"></picture> |

Ekranlar demo verisiyle (sanal ajanlar) gerçek uygulamadan alınmıştır. Konsol Türkçe/İngilizce ve aydınlık/karanlık temalıdır.

## Özellikler

- **Envanter:** Windows Update Agent ve `softwareupdate` ile eksik yamalar, yama seviyesi, üçüncü parti uygulamalar.
- **CVE motoru:** NVD, MSRC, CISA KEV ve EPSS; 0-100 risk skoru, PDF/Excel/CSV raporlar.
- **Otomatik iyileştirme:** Eksik uygulama ve Windows güncellemesini sunucu üreticisinden indirir, doğrular, paketler ve dağıtır; pilot aşamalı politikalarla kendiliğinden veya tek tıkla.
- **Hazır paketler:** winget ve Homebrew tanımlarından üretilen, günde iki kez yenilenen 13.000'den fazla uygulama.
- **Canlı terminal:** Tarayıcıda gerçek cmd, PowerShell, zsh; oturumlar kayıt altında.
- **Dağıtım:** İşletim sistemi yamaları, paket kütüphanesi (MSI, EXE, PKG, DMG) ve komutlar. Ed25519 imzalı işler, SHA-256 doğrulama, istemci başına hız sınırı.
- **Hedefleme:** Statik ve kurallı dinamik gruplar (OU, etiket, uygulama sürümü, eksik yama, risk), makine etiketleri, tüm filo.
- **Kontrol:** Zamanlanmış başlatma, kademeli dağıtım (pilot halka, başarı eşiği), otomatik yeniden deneme, bakım pencereleri, bildirimli yeniden başlatma, komutlarda dört göz onayı.
- **Erişim:** LDAPS ile Active Directory, OU kapsamlı roller (Yönetici, Teknisyen, Salt okunur), dış sistemler için API anahtarları, değiştirilemez denetim kaydı.
- **Ölçek:** Şube relay'leri, toplam ve saat bazlı hız sınırları, e-posta/Teams/Slack bildirimleri, zamanlanmış raporlar; isteğe bağlı uzaktan performans, servis ve kayıt defteri yönetimi.

## Mimari

```
BerOps ajanı ──mTLS 52311──▶ BerOps Server ◀──HTTPS 8443── Operatör (tarayıcı)
(Windows, macOS)             │   konsol · ajan API · CVE motoru
   ▲                         ├── PostgreSQL
   └── Relay (şube) ─mTLS────┘   └── LDAPS (Active Directory)
```

Go sunucu ve ajan, React/TypeScript konsol, PostgreSQL. Ayrıntı: [mimari](docs/mimari.md), [güvenlik modeli](docs/guvenlik.md), [varsayımlar](docs/varsayimlar.md).

## Ajan kaynak kullanımı

| Metrik | Hedef | Ölçülen (macOS, Apple Silicon) |
|---|---|---|
| Boşta CPU | < %1 | ~%0,07 |
| Bellek (RSS) | < ~50 MB | 11–16 MB (tam taramada en çok 21 MB) |

Tam envanter taraması 17–26 sn sürer; bu sürenin çoğu Apple sunucularına yapılan `softwareupdate` sorgusudur. Ajan süreci bu sürede 0,09 sn CPU kullanır.

## Geliştirme

Go 1.27.5+, Node.js 24+ ve Docker gerekir:

```bash
docker compose -f deploy/docker-compose.dev.yml up -d --wait
BER_TEST_DATABASE_URL='postgres://ber:ber@localhost:5432/postgres?sslmode=disable' go test -race ./...
npm --prefix console install && npm --prefix console test -- --run
```

Sunucu, ajan ve sanal ajanlarla çalıştırma: [geliştirme ortamı](docs/gelistirme.md).

## Belgeler

[Sunucu kurulumu](docs/kurulum-sunucu.md) · [Windows ajanı](docs/kurulum-ajan-windows.md) · [macOS ajanı](docs/kurulum-ajan-macos.md) · [Yama ve paket dağıtımı](docs/dagitim.md) · [Gelişmiş dağıtım](docs/gelismis-dagitim.md) · [Hazır paketler ve iyileştirme](docs/katalog-ve-iyilestirme.md) · [CVE motoru](docs/cve.md) · [Active Directory](docs/ad-entegrasyonu.md) · [Roller](docs/roller-ve-yetkiler.md) · [Uzaktan yönetim](docs/uzaktan-yonetim.md) · [API](docs/api.md) · [Relay](relay/README.md) · [Katkı](CONTRIBUTING.md) · [Güvenlik](SECURITY.md)

Paketler kod imzalı değildir; dosyaları sürümdeki `SHA256SUMS.txt` ile doğrulayın.

---

<p align="center">© 2026 Berkay Atağ · BerOps · <a href="LICENSE">Apache-2.0</a></p>
