# BerOps — Claude Code notları

Ajan tabanlı yama yönetim platformu. Mimari: `docs/mimari.md`, kararlar ve varsayımlar: `docs/varsayimlar.md`, sürümler: `CHANGELOG.md`.

## Kurallar

- Dokümantasyon, yorumlar, commit mesajları ve arayüz metinleri Türkçe; kod tanımlayıcıları İngilizce.
- Marka adı repoda geçmez; renkler yalnızca `design/tokens.css` içindeki `--ber-*` token'larıyla kullanılır.
- Yetki kontrolü her API uç noktasında sunucu tarafında (`authed(perm, …)`) yapılır; arayüzdeki kontrol yalnızca kullanıcı deneyimi içindir.
- Yeni arayüz metni hem `tr.json` hem `en.json` dosyasına eklenir.
- Şema değişikliği = yeni numaralı migration (`server/internal/store/migrations/`); mevcutlar düzenlenmez.
- Belirsiz bir noktada makul varsayım yap ve `docs/varsayimlar.md` dosyasına yaz.

## Komutlar

- Geliştirme veritabanı: `docker compose -f deploy/docker-compose.dev.yml up -d --wait`
- Go testleri: `BER_TEST_DATABASE_URL='postgres://ber:ber@localhost:5432/postgres?sslmode=disable' go test -race ./...`
- Konsol: `npm --prefix console run lint`, `npm --prefix console test -- --run`, `npm --prefix console run build`
- Hazır paket kataloğu (yerelde üretme): `go run ./server/cmd/berops-katalog -h`
- Aşama kapatma: `/asama-tamamla <no> <başlık>`

## Alanlar

İşler bu sınırlarla bölünürse birbirine karışmadan paralel yürür:

| Alan | Klasör | Kabul |
|---|---|---|
| Sunucu | `server/` | Go testleri; yeni uç nokta `openapi.yaml` ve `roller-ve-yetkiler.md` dosyalarına da yazılır |
| Ajan | `agent/`, `shared/` | Go testleri ve `GOOS=windows`, `GOOS=darwin` derlemesi |
| Konsol | `console/`, `design/` | lint, test, build; 1440 ve 390 piksel genişlikte bakış |
| Katalog | `server/internal/catalog/`, `server/cmd/berops-katalog/` | `catalog` testleri ve Canlı katalog denemesi iş akışı |
| Kurulum paketleri | `installers/`, `.github/workflows/` | CI'daki MSI ve pkg işleri (yerelde denenemez) |
| Belgeler ve tanıtım | `docs/`, `landing/` | Türkçe ve İngilizce metin birlikte |

`shared/protocol` ve migration numaraları ortaktır: aynı anda tek iş değiştirsin.

## Bulut iş kolları

- `.claude/settings.json` içindeki kancalar bulutta çalışmaz. Commit öncesi elle uygula: `gofmt -w` ve `npm --prefix console run lint`; repoya marka adı, özel anahtar veya token yazma.
- Ortam kurulum betiği: `scripts/bulut-ortam.sh` (PostgreSQL, Go ve npm bağımlılıkları).
- Dal: `ozellik/<konu>` veya `duzeltme/<konu>`, hedef `main`. Birleştirme ve `v*` etiketi yalnızca kullanıcının isteğiyle.
