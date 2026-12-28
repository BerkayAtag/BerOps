# Hazır Paketler ve Otomatik İyileştirme

BerOps, eksik güncellemeyi yalnızca göstermez: dosyayı üreticisinden indirir, doğrular, sessiz kurulum paketine çevirir ve makinelere dağıtır. İndirme yalnızca sunucuda yapılır; makineler paketi BerOps sunucusundan (veya şube relay'inden) alır.

## Hazır paketler

**Yazılım → Hazır paketler** sayfasında yaklaşık 10.000 Windows ve 3.500 macOS uygulaması listelenir.

| Düğme | Ne yapar? |
|---|---|
| **Hazırla** | Paketi indirip kütüphaneye ekler, kimseye göndermez. |
| **Kur** | Makine veya grup seçtirir; paket hazır olunca dağıtımı kendisi başlatır. |

### Katalog nereden gelir?

- Windows kayıtları `microsoft/winget-pkgs`, macOS kayıtları Homebrew Cask açık depolarından üretilir. BerOps bu depoların yalnızca tanımlarını kullanır; makinelere winget veya Homebrew kurulmaz.
- `katalog.yml` iş akışı kataloğu günde iki kez yeniden üretir. Sunucu 12 saatte bir yeni kataloğu alır. Her sürümde güncel bir kopya programa gömülüdür.
- Sessiz kurulumu güvenle yapılamayan uygulamalar (yalnızca kullanıcı profiline kurulanlar, özel adım isteyenler) kataloğa alınmaz.

### Windows ve Office güncellemeleri

Yamalar normalde Windows Update veya WSUS üzerinden kurulur. İyileştirme, eksik Windows güncellemesini **Microsoft Update Kataloğu**'ndan sunucuya indirip buradan dağıtır; böylece internete çıkamayan makineler de güncellenir. Bu yol Windows bileşen paketleri (`.msu`, `windows*.cab`) içindir. Office, Defender ve tek başına kurulabilir dosyası olmayan güncellemeleri makine kendi Windows Update veya WSUS kaynağından kurar.

## Otomatik iyileştirme

**Güvenlik → İyileştirme** sayfası iki bölümdür:

- **Yapılması gerekenler:** Envanter katalogla karşılaştırılır; eski uygulamalar ve eksik güncellemeler önceliğe göre sıralanır (önce aktif istismar edilenler, sonra riske göre). Her satırda tek tıkla **Düzelt** vardır.
- **Politikalar:** Açık politikalar 10 dakikada bir çalışır, gereken paketi hazırlatır ve dağıtımı oluşturur.

"Kritik açıkları otomatik kapat" politikası **kapalı** gelir; hiçbir makineye siz açmadan işlem gönderilmez.

| Ayar | Anlamı |
|---|---|
| Kapsam | Uygulamalar, işletim sistemi güncellemeleri, platformlar, gruplar |
| Tetikleyici | Yalnızca bilinen açığı kapatanlar veya tüm güncellemeler |
| Çalışma | Otomatik gönder veya yalnızca paketi hazırla |
| Pilot | Önce hedeflerin bir bölümü; başarı oranı tutarsa kalanı (10'dan az hedefte uygulanmaz) |
| Bakım penceresi | Kurulum yalnızca pencere içinde başlar |
| Hariç tutulanlar | Hiç güncellenmeyecek uygulamalar |

### Kendini sınırlama

- Aynı paket bir makinede iki aksiyonda başarısız olursa o makineye yeniden gönderilmez.
- Süren bir dağıtım varken aynı makineye ikinci kez gönderilmez.
- Kurulu türden farklı bir yükleyici gerekiyorsa (MSI yerine EXE) veya önce eski sürümün kaldırılması gerekiyorsa otomatik gönderim yapılmaz; elle dağıtılabilir.
- Uygulama adı kataloğa kesin olarak eşleşmiyorsa hiçbir şey yapılmaz: yanlış uygulamayı kurmaktansa eşleşmemek yeğlenir.
- Tüm işler normal aksiyondur: imzalanır, denetim kaydına yazılır, **İşler** sayfasından durdurulabilir.

## Doğrulama

| Kaynak | Sunucuda | Makinede |
|---|---|---|
| Windows uygulaması | Katalogdaki SHA-256 | İmzalı işteki SHA-256 |
| macOS uygulaması | Katalogdaki SHA-256 (üretici yayımlıyorsa) | SHA-256, ayrıca Gatekeeper onayı (`spctl`) |
| Windows güncellemesi | Yalnızca Microsoft adresleri, dosya adındaki SHA-1 | SHA-256, ayrıca Microsoft Authenticode imzası |

## Sınırlar

- **macOS sistem güncellemeleri:** Apple Silicon'da kullanıcının veya MDM'in onayı gerekir; otomatik gönderilmez.
- **Kullanıcı profiline kurulu uygulamalar** merkezden güncellenemez; listede ayrıca belirtilir.
- **App Store uygulamaları** katalogda değildir.
- **Lisans:** Uygulamaların lisansı üreticisine aittir. Ücretli bir ürünü kurmak lisans sağlamaz.
- Kataloğun içeriği topluluk depolarından gelir. Üretimde önce pilot grupta deneyin.

## Ağ ve ayarlar

Sunucunun üreticilerin indirme adreslerine HTTPS ile çıkabilmesi gerekir. En azından: `github.com`, `*.githubusercontent.com`, `catalog.update.microsoft.com`, `*.download.windowsupdate.com`, `*.delivery.mp.microsoft.com` ve kullandığınız uygulamaların indirme adresleri.

```yaml
catalog:
  enabled: true            # false: katalog eşitlenmez, dosya indirilmez
  url: https://github.com/BerkayAtag/BerOps/releases/download/katalog/katalog.json.gz
  sync_interval: 12h
  allow_private_hosts: false   # true: dosyalar iç ağdaki bir aynadan da indirilebilir
```

İnternete kapalı ortamda `enabled: false` yapın; paketleri **Yazılım → Kütüphanem** sayfasından elle yükleyin.
