# Değişiklik Günlüğü

Bu projedeki tüm önemli değişiklikler bu dosyada belgelenir.
Biçim [Keep a Changelog](https://keepachangelog.com/tr-TR/1.1.0/) esas alınarak hazırlanmıştır ve proje [Anlamsal Sürümleme](https://semver.org/lang/tr/) kullanır.

## [1.9.0] — 2026-12-31

**Güncelleme sırası: önce sunucu, sonra ajanlar.** 1.9.0 ajanı 1.8.0 ve öncesi sunucuyla çalışmaz.

### Eklendi

- **Hedef makine tablosu:** Aksiyon penceresinde arama, sıralama ve hızlı filtreler (çevrimiçi, oturumu açık, yeniden başlatma bekleyen, son 24 saatte rapor veren); işletim sistemi, üretici, model, etiket, grup ve son rapora göre süzme. Filtreye uyan en çok 10.000 makine tek tıkla seçilir; paket platformuna uymayanlar seçilmez.
- **Oturum kullanıcısı ve donanım bilgisi:** Ajan oturum açan kullanıcıyı, üreticiyi, modeli, seri numarasını ve son açılış zamanını bildirir. Yalnız son değer kurumun kendi sunucusunda saklanır. API: yeni makine filtreleri ve `/api/v1/machines/facets`.
- **Kurulum ertelemesi:** Kullanıcı paket kurulumunu 0–5 kez, her seferinde 1–240 dakika erteleyebilir. Erteleme diğer işleri bekletmez; bilgisayar yeniden başlasa da kalan hak korunur. 1.9.0 Windows ajanı gerekir.
- **BerAI:** Katalog 185'ten 401 göreve çıktı; 19 betik şablonu ve "bu komut ne yapar" açıklaması eklendi. Silen şablonlar ilk çalıştırmada yalnız listeler. Model ağırlıkları eğitilmedi; komutlar ve betikler çalıştırılarak doğrulanmadı.

### Değişti

- Aksiyon penceresi yenilendi: solda numaralı adım menüsü (dar ekranda yatay şerit), daha geniş alan, yeni kart ve özet görünümü.
- Bağlantılardaki alt çizgiler kaldırıldı; metin içi bağlantılar renk ve kalınlıkla ayrılır.

### Düzeltildi

- Yeniden başlatma, bilgisayar gerçekten açılmadan başarılı bildirilmiyor; süren kapanış 30 dakika beklenir.
- Ajan "çalışıyor" bildiriminin hemen ardından durursa ertelenebilir kurulum "çalışıyor" durumunda takılmıyor. Hizmet düzgün durduysa iş açılışta sürer; ani kapanmada başarısız bildirilir ve yeniden kurulmaz.
- Sunucuya ulaşılamadığı için iletilemeyen iş sonuçları dakikada bir yeniden gönderilir.
- Kalan geçerlilik süresi pencereye yetmeyen bilgilendirme gösterilmiyor.
- BerAI, PowerShell yorum satırlarını değiştirici komut saymıyor; `gpresult` dosya çıktısını ve `Test-ComputerSecureChannel -Repair` komutunu değiştirici sayıyor.

### English

- **Upgrade the server first, then the agents;** a 1.9.0 agent does not work with a 1.8.0 or older server.
- Added: target machine table with filters and select-all (up to 10,000), signed-in user and hardware details, deferrable installs (0–5 times, 1–240 minutes; needs a 1.9.0 Windows agent), and BerAI with 401 tasks, 19 script templates and command explanations. Commands and scripts were not verified by execution.
- Changed: redesigned action window with a step menu; link underlines removed.
- Fixed: restarts are reported successful only after the computer has restarted; deferrable installs no longer stay "running" if the agent stops right after reporting it; undelivered job results are resent every minute; notices without enough validity left are not shown; BerAI no longer treats PowerShell comments as changing commands.

## [1.8.0] — 2026-12-31

- Aksiyon ve paket gönderimi küçültülebilir, sekmeli pencerede açılır: İçerik, Hedef, Zamanlama ve yürütme, Kullanıcı bildirimi, Yeniden başlatma, Özet (sekmeler aksiyon türüne göre görünür). Küçültülen taslaklar alttaki dock'ta bekler; hazır mesaj ve süre seçenekleri ile kullanıcı penceresi önizlemesi eklendi.
- BerAI: 185 görevlik doğrulanmış CMD/PowerShell kataloğu, geri getirim, değiştirici komut uyarısı, zararlı istek reddi ve geniş ürün rehberi. Model ağırlıkları eğitilmedi; PowerShell komutları çalıştırılarak doğrulanmadı.
- Düzeltme: Sunucu açılışta PostgreSQL'i bekler (en çok 15 dakika); bilgisayar yeniden başladığında veritabanı geç hazır olunca servis artık durmaz.
- EN: Actions and package deployments open in minimizable, tabbed windows with a draft dock, ready-made messages and durations, and a preview. BerAI adds a validated 185-task CMD/PowerShell catalog, retrieval, warnings for changing commands, refusal of harmful requests and a broader product guide; model weights were not trained and PowerShell commands were not verified by execution. Fixed: the server waits for PostgreSQL at startup instead of stopping after a reboot.

## [1.7.0] — 2026-12-30

- Windows MSI ajanında bilgilendirme, kurulum öncesi geri sayım ve ertelenebilir yeniden başlatma. Zorlama varsayılan olarak kapalıdır.
- BerAI yerel ürün rehberinden seçtiği kaynağı doğrular; model ağırlıkları değişmedi.
- Windows MSI agents: notices, pre-install countdown and deferrable restarts. Forced restart is opt-in. BerAI checks local references without retraining.

## [1.6.0] — 2026-12-30

- Tekil işleri ve toplu paketleri yeni hedeflerle yeniden gönderme, çoklu yama seçimi.
- BerAI için Türkçe ürün bilgisi ve kabuğa özel örnekler. İndirme ve 3010 durum açıklamaları; Windows sunucu ve ajan MSI simgeleri.
- EN: Resubmit individual jobs and bundles with fresh targets, select multiple patches, use local assistant guidance, view download/restart hints and Windows installer icons.

## [1.5.0] — 2026-12-30

- İyileştirmede hedef ve dağıtım seçenekleri; sıralı yazılım, yama ve komut adımları ile taşınabilir JSON şablonları.
- BerAI yerel yardım paneli ve kullanıcı denetimli CMD/PowerShell taslakları.
- EN: Targeted remediation, ordered software, patch and command bundles, reusable JSON templates and local BerAI assistance.

## [1.4.1] — 2026-12-29

### Düzeltildi

- Veri akışı duran paket indirmesi sonsuza kadar beklemiyor; zaman aşımına uğruyor ve kaldığı yerden sürdürülebiliyor.
- Kısmi indirmede hatalı `Content-Range` yanıtı reddediliyor.
- Yeni aksiyon sayfasında ilk 500 kaydın dışındaki ön seçili makineler artık hedeften sessizce düşmüyor.
- `C` yereliyle kurulmuş PostgreSQL'de Türkçe karakterli etiket kaydı sunucu hatası vermiyor; etiket eşleşmesi yerelden bağımsız.

## [1.4.0] — 2026-12-28

### Eklendi

- **Canlı terminal:** Makine sayfasından tarayıcıda gerçek cmd, PowerShell, zsh veya sh oturumu. Çıktı anında gelir, oturum açık kalır; Ctrl+C, ok tuşları ve soru soran komutlar çalışır. Oturumlar denetim için kaydedilir. 1.4 ajanı gerekir.
- **Hazır paketler:** Yaklaşık 10.000 Windows ve 3.500 macOS uygulaması. Sunucu dosyayı üreticisinden indirir, doğrular, paketler ve dağıtır. Katalog günde iki kez yenilenir.
- **Otomatik iyileştirme:** Eski uygulamalar ve eksik güncellemeler sürekli izlenir; tek tıkla veya politikayla kapatılır. Pilot aşama, bakım penceresi ve hariç tutma desteklenir. Hazır politika kapalı gelir.
- **Windows güncellemelerini sunucudan dağıtma:** Eksik güncelleme Microsoft Update Kataloğu'ndan sunucuya indirilir.
- **Tek dosyayla ajan kurulumu:** Konsoldan inen MSI ve PKG parametre istemez; sunucu adresi ve kayıt anahtarı dosyanın içindedir.
- **Uyandırma bağlantısı:** İşler ve uzaktan oturumlar heartbeat beklemeden saniyeler içinde başlar.
- Yeni izinler: `remote.terminal`, `remediation.manage` (yalnızca Yönetici).

### Değişti

- Sol menü 21 öğeden 7'ye indi; ilgili sayfalar sekmelerde, ayarlar tek başlık altında. Adresler değişmedi.
- Ajan paketleri sunucu kurulumuyla birlikte gelir; ajan güncellemesi için paket yüklemek gerekmez.

### Güvenlik

- Windows ajanı açılışta veri klasöründeki mevcut dosyaların izinlerini sıfırlarken panikliyor ve bu adımı atlıyordu; klasörün kendisi korunuyordu. Giderildi ve testi eklendi.
- Go 1.27.5'e yükseltildi (`GO-2026-7049`, `GO-2026-7051`, `GO-2026-7052`).
- Konsolun geliştirme araçlarındaki `vite`, `parse5`, `semver` ve `minimatch` uyarıları kapatıldı.

## [1.3.1] — 2026-11-14

### Düzeltildi

- Konsolda makine, filtre veya detay adresi değiştiğinde önceki kaydın verileri yeni kayıt altında gösterilmiyor. Geç gelen eski yanıtlar yeni ekranı değiştirmiyor.
- Sunucuya ulaşılamadığında veya çıkış isteği reddedildiğinde konsol artık çıkış yapılmış gibi davranmıyor; hata gösteriliyor ve yeniden denenebiliyor.
- Çevrimdışı Windows güncelleme kataloğunun kesilen indirmeleri `If-Range` ile katalog sürümü doğrulanarak sürdürülüyor. Katalog değiştiğinde baştan indiriliyor; HTTP 416 yanıtı sonraki taramaları kilitlemiyor.
- JSON API, ilk değerden sonraki ikinci değerleri ve bozuk ek veriyi reddediyor; gövde boyut sınırı sondaki boşluklara da uygulanıyor.
- İstek günlüğü ara katmanı artık bağlantı denetimini alt katmana iletiyor; büyük paket yükleme ve indirmelerinde özel zaman aşımı ayarları gerçekten uygulanıyor.

### Testler

- Kayıt değişimi, geç gelen yanıt, başarısız çıkıştan sonra yeniden deneme, JSON gövde sınırı ve katalog indirme kurtarması için regresyon testleri eklendi.
- Windows MSI güncelleme testi, yeni ajan servisi başladıktan sonra yükleyicinin uygulama kaydını tamamlamasını bekliyor; erken denetimden kaynaklanan aralıklı hata giderildi.

### Güvenlik

- Go derleyicisinin asgari sürümü 1.27.4'e yükseltildi. Güvenlik taramasının saptadığı `GO-2026-6859` (`net/http` istek gövdesi sınırı sırasında sunucu çökmesi) giderildi.
- Konsolun geliştirme araçlarında kullanılan `minimatch`, `GHSA-g3hv-75wg-m249` kaynak tüketimi açığını kapatan 11.0.1 ve üzeri sürüme sabitlendi; üretim bağımlılıkları değiştirilmedi.

## [1.3.0] — 2026-11-03

### Eklendi

- **Konsoldan ajan güncellemesi:** Yeni "Ajan güncellemesi" aksiyonu, kütüphanedeki `BerOps-Agent-x64.msi` (Windows) veya `BerOps-Agent.pkg` (macOS) paketini makinelere ve gruplara gönderir. Ajan yükleyiciyi kendinden bağımsız çalıştırır, yeniden başlar ve sonucu yeni sürüm bildirir. Makineler listesinde seçili makineler için "Ajanı güncelle" düğmesi.
- **Kaldırma koruması:** Ayarlar → Ajan sayfasından açılan filo geneli kaldırma kodu. Açıkken ajan yalnızca `msiexec /x … UNINSTALLCODE=…` veya `sudo berops-agent-uninstall -code …` ile kaldırılabilir; yükseltmeler kod istemez. Kod saklanmaz, yalnızca tuzlu PBKDF2-SHA256 özeti tutulur.
- **Ajan sertifikası yenileme:** Ajan, sertifikasının ömrünün yarısı geçince mevcut anahtarıyla yeni sertifika ister; önceki sertifika süresi bitene kadar geçerli kalır. Önceden bir yıl sonra ajanların yeniden kayıt olması gerekiyordu.
- Yeni `agents.manage` izni (yalnızca Yönetici).
- CI: Windows ve macOS'ta kayıt → uzaktan güncelleme → kaldırma koruması uçtan uca testi.

### Güvenlik

- Windows'ta ajan veri dizini (`%ProgramData%\BerOps\Agent`) artık `ProgramData` izinlerini devralmıyor; yalnızca SYSTEM ve Administrators erişebilir. Önceden standart kullanıcılar dizini okuyabiliyor ve paket önbelleğine dosya yerleştirebiliyordu. Ajan servisi her açılışta izinleri düzeltir.
- Kaldırma kodu en az 12 karakter; özet yalnızca onaylı ajanlara gönderilir.

### Değişti

- Konsol tabloları TanStack Table 9'a taşındı.
- Ajan MSI'ı aynı sürüm yeniden kurulduğunda ikinci bir kayıt oluşturmaz.
- Denetim kaydı filtresine gruplar, uzaktan yönetim, kayıt anahtarları, API anahtarları, relay ve CVE kaynakları eklendi.

### Düzeltildi

- Aksiyon detayında yeniden başlatma ve ajan günlüğü aksiyonları için var olmayan bir izin denetlendiğinden iptal ve "sonraki aşamayı başlat" düğmeleri yetkili kullanıcıya da gösterilmiyordu.
- Aksiyon oluşturma denetim kaydında grup, tüm filo, yeniden deneme ve zamanlanmış başlangıç parametreleri eksikti.
- macOS kaldırma CI adımı, beklenen hatayı `bash -e` altında doğrulamıyordu.
- Konsolda yalnızca `agents.manage` izni olan kullanıcı "Yeni aksiyon" düğmesini göremiyordu.
- Bildirim testi sabit bir tarihe bağlı olduğundan 2 Kasım 2026'dan sonra başarısız oluyordu.
- Sunucunun iç CA'dan ürettiği ajan ve konsol TLS sertifikaları yalnızca açılışta, 90 gün geçerli olarak üretiliyordu. Servis 90 günden uzun kesintisiz çalışınca sertifikanın süresi doluyor ve tüm ajanlar bağlantıyı kaybediyordu. Sertifikalar artık süreleri dolmadan, yeniden başlatma gerekmeden yenilenir.
- Bakım pencereleri yaz saati geçişi olan günlerde bir saat kayık açılıyordu (başlangıç "gece yarısı + dakika" olarak hesaplanıyordu).
- macOS'ta ajan güncellemesi, yükleyicinin çıkış kodu dosyası yazılırken okunursa yanlışlıkla başarısız sayılabiliyordu.
- Depoya `.gitattributes` eklendi: Windows'ta açılan kopyada CRLF satır sonları `npm run lint` ve `gofmt` denetimlerini bozuyordu.

## [1.2.0] — 2026-11-01

### Eklendi

- **Gruplar:** Statik gruplar ve kurallı dinamik gruplar (platform, işletim sistemi, yama seviyesi, makine adı, AD OU, etiket, uygulama ve sürümü, eksik yama, ajan sürümü, risk). Kaydetmeden önizleme.
- **Etiketler:** Makine detayından etiket ekleme; makineler listesinde grup ve etikete göre süzme.
- **Hedefleme:** Aksiyonlar gruplara ve tüm filoya gönderilebilir.
- **Otomatik yeniden deneme:** Başarısız hedefler en çok 5 kez, verilen aralıkla yeniden denenir; aksiyon detayında deneme sayısı ve sonraki deneme zamanı gösterilir.
- **Hız sınırları:** Toplam sunucu çıkış sınırı, saat bazlı istemci hız profilleri ve relay için `-max-kbps`.

## [1.1.0] — 2026-11-01

### Eklendi

- **Gösterge paneli:** En çok eksik olan 10 yama, açığı olan uygulama sürümleri ve son işler.
- **Zamanlanmış başlatma:** Aksiyonlar belirli bir tarih/saatte başlar; geçerlilik ve kademe gecikmeleri bu zamandan sayılır.
- **Yeniden başlatma yönetimi:**
  - Çıkış kodu 3010/1641 olan hedefler "yeniden başlatma bekliyor" olarak işaretlenir.
  - Bildirimli ve süreli yeniden başlatma aksiyonu (`restart`) eklendi.
- **Ajan günlükleri:** Makine detayından istenir (`collect_logs`); makine detayına iş geçmişi sekmesi eklendi.
- **Kayıt defteri:** Oturumdaki değişiklikler önceki değerleriyle listelenir ve tek tıkla geri alınır.
- **Bildirimler:** Başarısız dağıtım, filoda yeni kritik CVE (CVSS 9+) ve 24 saattir çevrimdışı makine.
- **API anahtarları:** Dış sistemler için rol ve OU kapsamlı Bearer anahtarları; konsolda yönetim sayfası.

### Değişti

- Konsol bağımlılıkları: jsdom 30, vitest 5. TypeScript 7 güncellemesi, typescript-eslint desteğine kadar bekletiliyor.
- CI eylemleri: dependency-review 5, setup-node 7, setup-go 7.

## [1.0.1] — 2026-11-01

### Değişti

- Tanıtım sayfası BeRDP ve WFI ile aynı tasarım diline taşındı:
  - Aydınlık varsayılan, yuvarlak tema düğmesi, kısa metinler.
  - Ekran görüntüleri seçilen dile (TR/EN) ve temaya (aydınlık/karanlık) göre değişir.
  - Görsele tıklanınca büyük görünüm açılır (ok tuşları, Esc).
- README kısaltıldı; temaya göre değişen ekran görüntüleri eklendi. Geliştirme adımları `docs/gelistirme.md` dosyasına taşındı.
- Kurulum dosyalarının adı sürüm numarası içermiyor (`BerOps-Server-x64.msi`, `BerOps-Agent-x64.msi`, `BerOps-Agent.pkg`); `releases/latest/download/...` bağlantıları her sürümde çalışır.

### Düzeltildi

- Konsolun ürettiği kurulum komutlarındaki dosya adları, sürümdeki dosya adlarıyla uyuşmuyordu.
- Ajan indir sayfasındaki düğmeler sürüm sayfasına gidiyordu; artık dosyayı doğrudan indirir.
- Sürüme gereksiz `.wixpdb` hata ayıklama dosyaları ekleniyordu.

## [1.0.0] — 2026-10-31

İlk kararlı sürüm: spesifikasyondaki sekiz aşamanın tümü. Ürün adı **BerOps**.

### Eklendi — Aşama 8: Yama dağıtımı, paketleme ve yayın

- **İşletim sistemi yaması dağıtımı:**
  - `deploy_patch` aksiyon türü ve `actions.deploy_patch` izni.
  - Yamalar sayfasında filo geneli eksik güncellemeler ve kademeli, pencereye uygun dağıtım.
  - Windows'ta Windows Update Agent betiği (3010 başarılı sayılır), macOS'ta `softwareupdate`.
  - Kurulumdan sonra ajan tam tarama yapar.
- **Windows MSI'ları (WiX v5, Yayımcı: Berkay Atağ):**
  - **Sunucu:** Sihirbaz (PostgreSQL, portlar, ad, TLS, ilk yönetici), servis, güvenlik duvarı.
  - **Ajan:** Sessiz kurulum (`SERVER`, `REGKEY`, `CAHASH`), temiz kaldırma.
- **macOS `.pkg`:** Universal ikili dosya, launchd daemon'ı, MDM tercihleri, PPPC profili, kaldırma betiği, isteğe bağlı imza ve notarization.
- **Docker:** Sunucu imajı ve `deploy/docker-compose.yml`; `BER_HOSTNAMES` ortam değişkeni.
- **CI:** MSI'ları kurup Yayımcı alanını, servisleri, konsol girişini ve temiz kaldırmayı doğrulayan iş; macOS paket kurulum ve kaldırma işi; Docker derlemesi.
- **Release iş akışı (`v*`):** MSI'lar, pkg, Linux sunucu ve relay arşivleri, çok mimarili GHCR imajı, `SHA256SUMS.txt`, imza durumunu belirten sürüm notu.
- **`berops-server setup`:** Yapılandırma, migration ve ilk yönetici.
- Sunucu ve ajan Windows'ta SCM servisi olarak çalışır (`shared/service`).
- Konsol: Ajan indir sayfası (kayıt anahtarları ve kurulum komutları), Yamalar sayfası.
- Tanıtım sayfası (`landing/`) ve GitHub Pages iş akışı.
- Belgeler: sunucu, Windows ajanı ve macOS ajanı kurulumu, güvenlik modeli; `docs/ad.md` → `docs/ad-entegrasyonu.md`.

### Değişti

- Yapılandırılmamış ajan çıkmak yerine yapılandırmayı bekler (anahtarsız kurulum, sonradan GPO/MDM yapılandırması).
- Sanal ajanlar GUID biçimli güncelleme kimlikleri üretir.
- Konsolun ürettiği kurulum komutları yeni paket adlarını ve yollarını kullanır.

### Eklendi — Aşama 7: Relay, bakım pencereleri, kademeli dağıtım, bildirimler

- **BerOps Relay (`berops-relay`):**
  - Ajan TLS'ini sonlandırır; ajan sertifikasını doğrulayıp `X-Ber-Agent-Cert` ile sunucuya iletir.
  - Paketleri sunucu yetkisi aldıktan sonra bir kez indirir, SHA-256 ile doğrular, önbellekten hız sınırlı ve Range destekli verir.
  - LRU önbellek temizliği yapar.
- Sunucu: relay sertifikaları (`berops-server relay create`), relay listesi ve iptali, relay'e özel paket dosyası uç noktası.
- **Bakım pencereleri:** Haftanın günleri, başlangıç, süre, saat dilimi ve OU kapsamı. "Bakım penceresine uy" seçilen aksiyonlar yalnızca pencere içinde verilir.
- **Kademeli dağıtım:**
  - 2–5 aşama; sihirbazda pilot ve halka hazır ayarları.
  - Gecikme ve başarı oranı eşiğiyle otomatik ilerleme; eşik altında duraklama.
  - "Sonraki aşamayı başlat" düğmesi; hedeflerde aşama bilgisi.
- **Bildirimler:**
  - Kanallar: e-posta (STARTTLS/TLS) ve webhook (genel JSON, Teams, Slack, HMAC-SHA256 imzası). Deneme gönderimi.
  - Olaylar: aksiyon tamamlandı, filoda yeni KEV açığı, CVE kaynağı eşitlenemedi. Her olay tekilleştirilerek bir kez gönderilir.
- **Zamanlanmış raporlar:** PDF/Excel/CSV, günlük veya haftalık, e-posta eki olarak; her gönderim denetim kaydına yazılır.
- Konsol: Ayarlar altında Relay sunucuları, Bakım pencereleri ve Bildirimler sayfaları; sihirbaza kademeli dağıtım ve bakım penceresi seçenekleri; aksiyon detayında aşama durumu.
- Belgeler: `docs/gelismis-dagitim.md`, `relay/README.md`.

### Düzeltildi

- Oturumun oluşturma ve son etkinlik zamanı uygulama saatinden yazılıyor (önceden veritabanı saati kullanılıyordu; saatler farklıysa boşta kalma süresi yanlış hesaplanabiliyordu).

### Eklendi — Aşama 6: Uzaktan yönetim

- İsteğe bağlı uzaktan yönetim: genel ana anahtar ve makine başına özellikler (performans, servisler, kayıt defteri okuma/yazma), varsayılan kapalı.
- Oturum tabanlı uzun yoklama; Ed25519 imzalı istekler; ajan tarafında da özellik denetimi.
- Performans: CPU, bellek, takas, diskler, en çok kaynak kullanan süreçler (gopsutil, cgo'suz).
- Servisler: Windows servis yöneticisi (başlat/durdur/yeniden başlat); macOS launchd (listeleme, kickstart, durdurma).
- Windows kayıt defteri: gezinme, değer yazma ve silme; önceki değer denetim kaydına yazılır.
- Denetim: oturum açılışı; durum değiştiren işlemler gönderilmeden önce ve sonuçlarıyla birlikte kaydedilir.
- Konsol: makine detayında "Uzaktan yönetim" sekmesi, Ayarlar → Uzaktan yönetim sayfası.

### Eklendi — Aşama 5: Active Directory, yetki kapsamları ve denetim ekranı

- Active Directory (yalnızca LDAPS):
  - Hizmet hesabıyla arama, kullanıcı parolasıyla doğrulama, iç içe grup üyelikleri.
  - Grup → rol ve OU kapsamı eşlemeleri; en yetkili rol seçimi.
  - Bağlantı ve kullanıcı testi; ajansız AD bilgisayarları listesi.
  - AD erişilemezse 503 ve kurtarma hesabı önerisi.
- Gizli değer şifreleme (AES-256-GCM, `data_dir/pki/secret.key`); AD hizmet hesabı parolası API'den dönmez.
- OU kapsamlı yetki: makineler, filo özeti, güvenlik açıkları, risk özeti, aksiyonlar, raporlar, paket güncelleme listesi ve AD bilgisayarları kapsama göre süzülür; kapsam dışı hedefli işlemler reddedilir.
- Kullanıcı yönetimi:
  - Yerel kullanıcı oluşturma; rol/kapsam/durum/parola değiştirme.
  - Son yönetici ve kendini kilitleme koruması.
  - Değişiklikte oturumların kapatılması.
  - Kullanıcının kendi parolasını değiştirmesi.
- Denetim kaydı: filtreler (arama, eylem öneki, sonuç, tarih), sayfalama, CSV/Excel dışa aktarma.
- Konsol: Kullanıcılar, Active Directory, Denetim Kaydı ve Hesabım sayfaları; menü öğeleri izinlere göre gösterilir.

### Eklendi — Aşama 4: Paket kütüphanesi ve dağıtım

- Paket kütüphanesi:
  - Türler: MSI, EXE, PKG, DMG ve "dosya + komut".
  - Akış halinde yükleme, sunucuda SHA-256, içerik adresli depolama.
  - Kurulu uygulama kalıbıyla güncelleme gereken makinelerin tespiti.
- Aksiyonlar:
  - Paket dağıtımı ve komut çalıştırma (cmd, PowerShell, sh, zsh).
  - Hedef başına durum, çıkış kodu, stdout/stderr.
  - Zaman aşımı, geçerlilik, iptal.
  - İsteğe bağlı dört göz onayı.
- Ed25519 aksiyon imza anahtarı:
  - Hedef başına imzalı iş tanımı.
  - Ajanda anahtar sabitleme ve imza/makine/süre/SHA-256 doğrulaması.
  - Tekrar oynatmaya karşı iş günlüğü.
- İstemci başına hız sınırı (varsayılan 10 Mbps, Range ile kaldığı yerden devam); Windows Update kataloğuna da uygulanır.
- Ajan:
  - İş yürütücüsü: betik dosyası, UTF-8 çıktı.
  - Zaman aşımında süreç ağacının sonlandırılması (Windows Job Object, macOS süreç grubu).
  - DMG kurulumu.
  - Kurulumdan sonra değişiklik taraması.
- Denetim: aksiyon oluşturma fail-closed; komut metni kayda yazılır.
- Konsol:
  - Paket Kütüphanesi (yükleme ilerlemesi) ve paket detayı.
  - Aksiyonlar listesi, yeni aksiyon sihirbazı ve aksiyon detayı (çıktılar, onay/iptal, canlı yenileme).
  - Aktarım ayarları.
  - Makine listesinde ve detayında "Paket gönder / Komut çalıştır".
- Simülatör işleri gerçek ajanla aynı yoldan alır, indirir ve doğrular.

### Eklendi — Aşama 3: CVE motoru ve raporlar

- CVE kaynakları:
  - CISA KEV, FIRST EPSS, Microsoft MSRC (CVRF) ve NVD CVE API 2.0 eşitleyicisi.
  - Artımlı NVD eşitlemesi, hız sınırına uyum ve yeniden deneme.
  - Değişen MSRC belgelerinin yeniden işlenmesi.
  - İnternet erişimi olmayan ortamlar için çevrimdışı klasör modu.
  - `berops-server cve sync` komutu.
- Korelasyon motoru:
  - Windows yapı numarası ↔ MSRC `FixedBuild` karşılaştırması.
  - Eksik KB → CVE eşlemesi.
  - macOS sürümü ve üçüncü parti uygulamalar için NVD CPE sürüm aralıkları.
  - NVD'ye karşı doğrulanmış ürün sözlüğü; konsoldan özel uygulama → CPE kuralları.
- Risk skoru (CVSS, EPSS, KEV, fidye yazılımı), makine risk özeti ve günlük uyumluluk anlık görüntüleri.
- Veritabanı tabloları: `cves`, `cve_cpe_matches`, `msrc_remediations`, `kev`, `epss`, `feed_status`, `app_cpe_rules`, `machine_vulnerabilities`, `machine_risk`, `compliance_snapshots`.
- Konsol API'si:
  - Zafiyet listesi ve CVE detayı.
  - Makine zafiyetleri.
  - Gösterge paneli risk özeti.
  - CVE kaynak durumu, eşitleme ve kurallar.
  - Rapor dışa aktarma.
  - Makine listesinde risk ve açık sayısı sütunları ile sıralaması.
- Raporlar:
  - Dört rapor: uyumluluk, zafiyet, eksik yama ve uygulama envanteri.
  - Biçimler: PDF (Türkçe karakter destekli, marka renkli), Excel (XLSX) ve CSV (UTF-8 BOM, formül enjeksiyonu koruması).
  - Türkçe ve İngilizce, kullanıcının saat diliminde.
- Konsol:
  - Güvenlik Açıkları ve CVE detay sayfaları.
  - Makine detayında risk kartları ve açık sekmesi.
  - Gösterge panelinde risk bölümü, önem dağılımı, uyumluluk eğilimi, en riskli açıklar ve makineler.
  - Raporlar sayfası ve CVE kaynakları ayar sayfası.

### Eklendi — Aşama 2: Envanter ve tespit

- Ajan envanteri: işletim sistemi ve donanım, yama seviyesi, kurulu yamalar, eksik güncellemeler ve üçüncü parti uygulamalar (Windows ve macOS).
- Windows: kayıt defteri (64/32 bit, kullanıcı hive'ları), MSI ve AppX uygulamaları; Windows Update Agent ile çevrimiçi ve `wsusscn2.cab` ile çevrimdışı eksik güncelleme taraması (KB, sınıflandırma, MSRC önemi, CVE); AD OU ve bekleyen yeniden başlatma tespiti.
- macOS: `.app` paketleri, pkg makbuzları, Homebrew; `softwareupdate --list` ile eksik güncellemeler; kurulum geçmişinden kurulu güncellemeler.
- Kaynak kısıtlama: Windows'ta Job Object CPU sert sınırı ve düşük öncelik, macOS'ta arka plan QoS; ajan içi CPU bütçesi; pil ve kullanıcı etkinliğinde erteleme.
- Tarama zamanlayıcısı: tam (24 sa) ve değişiklik (4 sa) taramaları, jitter, bölüm özetleriyle yalnızca değişenlerin gönderilmesi, başarısız yüklemelerin yeniden denenmesi, sunucunun tam envanter isteği.
- Sunucu: `machine_inventory`, `installed_patches`, `missing_patches`, `installed_apps`, `agent_settings` tabloları; gzip envanter yükleme; Range destekli katalog indirme; heartbeat'te ayar ve tarama talimatları.
- Konsol API'si: filtreli/sıralı/sayfalı makine listesi, filo özeti, makine detayı ve alt listeleri, toplu yeniden tarama, ajan ayarları.
- Konsol: makine listesi (arama, filtre, sıralama, sayfalama, toplu seçim), makine detay sayfası, gösterge panelinde uyumluluk ve dağılım, ajan ayarları sayfası.
- `berops-agent inventory` tanılama komutu; simülatöre gerçekçi sahte envanter.

### Eklendi — Aşama 1: Temel altyapı

- Monorepo iskeleti (`agent/`, `server/`, `relay/`, `console/`, `design/`, `landing/`, `installers/`, `docs/`) ve tek Go modülü.
- Mimari dokümanı, veritabanı şeması planı ve varsayımlar belgesi.
- PostgreSQL şeması: `users`, `sessions`, `registration_keys`, `machines`, `audit_log` (değiştirilemez); gömülü migration çalıştırıcısı.
- Sunucunun iç sertifika otoritesi (ECDSA P-256): ajan API'si için sunucu sertifikası, ajan CSR imzalama.
- Ajan kaydı: kayıt anahtarı (kullanım sayısı, süre, yönetici onayı), CA parmak izi pin'i ile ilk güven.
- mTLS heartbeat: sertifika seri numarası kontrolü, reddedilen makinelerin engellenmesi.
- Konsol API'si: giriş/çıkış, oturum (Argon2id, `__Host-` çerez, CSRF, boşta kalma zaman aşımı), giriş hız sınırı, güvenlik başlıkları (CSP, HSTS).
- Granüler izinler ve Admin / Teknisyen / Salt Okunur rolleri; reddedilen istekler denetim kaydına yazılır.
- OpenAPI 3.1 tanımı (`/api/openapi.yaml`).
- `berops-server` komutları: `serve`, `migrate`, `admin create`, `regkey create`, `version`.
- `berops-agent` (Windows servisi desteğiyle): `configure`, `enroll`, `run`, `status`, `version`; jitter ve üstel geri çekilmeli heartbeat, döngüsel log dosyaları.
- `berops-agentsim`: çok sayıda sanal ajanı simüle eden test aracı.
- Konsol: giriş ekranı, gösterge paneli iskeleti, Türkçe/İngilizce, açık/karanlık tema; ortak tasarım token'ları (`design/tokens.css`).
- GitHub Actions: Go lint/test/govulncheck, Windows ve macOS ajan testleri, çapraz derleme, konsol lint/test/derleme, CodeQL, bağımlılık incelemesi, Dependabot.

[Yayımlanmamış]: https://github.com/BerkayAtag/BerOps/compare/v1.3.0...HEAD
[1.3.0]: https://github.com/BerkayAtag/BerOps/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/BerkayAtag/BerOps/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/BerkayAtag/BerOps/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/BerkayAtag/BerOps/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/BerkayAtag/BerOps/releases/tag/v1.0.0
