# Windows ajanı kurulumu

Windows ajanı `BerOpsAgent` adlı bir Windows servisi olarak `LocalSystem` hesabıyla çalışır. Kurulum paketi: `BerOps-Agent-x64.msi` ([GitHub Releases](https://github.com/BerkayAtag/BerOps/releases/latest)). Yayımcı alanı **Berkay Atağ**'dır.

**Desteklenen sürümler:** Windows 10/11 ve Windows Server 2016 veya üstü (x64).

## Kurulum

1. Konsolda **Makineler → Ajan kur** sayfasını açın, **Windows için indir (MSI)** düğmesine basın.
2. İnen dosyayı makinede çalıştırın. Başka bir şey girmeniz gerekmez.

Dosya sunucu adresini, kayıt anahtarını ve CA parmak izini içinde taşır; aynı dosya istediğiniz kadar makinede kullanılabilir. Makine yaklaşık bir dakika içinde konsolda görünür. Sessiz kurulum:

```bat
msiexec /i BerOps-Agent-x64.msi /qn
```

> Dosya bir kayıt anahtarı taşır; parola gibi koruyun. Gerekirse **Seçenekler** altından geçerlilik süresi, kullanım sınırı veya yönetici onayı ekleyin. Anahtarı iptal ettiğinizde dosya yeni kayıt yapamaz, kurulu ajanlar etkilenmez.

Bağlantı bilgisinin eklenmesi MSI'ın varsa kod imzasını geçersiz kılar. İmzalı dosya şart olan yerlerde GitHub'daki genel MSI'ı parametrelerle kurun.

### Parametreli kurulum (genel MSI)

[GitHub Releases](https://github.com/BerkayAtag/BerOps/releases/latest) sayfasındaki genel dosya parametre ister:

```bat
msiexec /i BerOps-Agent-x64.msi /qn SERVER="https://ber.ornek.local:52311" REGKEY="berreg_..." CAHASH="sha256:..."
```

| Özellik | Açıklama |
|---|---|
| `SERVER` | Sunucunun (veya şube relay'inin) ajan adresi |
| `REGKEY` | Kayıt anahtarı. Günlüğe yazılmaz, kayıt başarılı olunca yapılandırmadan silinir. |
| `CAHASH` | Sunucu CA parmak izi. Ajan sunucuyu bu değerle doğrular; ilk bağlantıdaki ortadaki adam saldırısını önler. |

`REGKEY` verilmezse servis kurulur ve yapılandırma bekler. Yapılandırma sonradan şu komutla yazılabilir; servis 30 saniye içinde kaydı başlatır:

```bat
"C:\Program Files\BerOps\Agent\berops-agent.exe" configure -server https://ber.ornek.local:52311 -key berreg_... -ca-hash sha256:...
```

Kayıt anahtarı **onay gerektirecek** şekilde oluşturulduysa makine konsolda *Onay bekleyen* olarak görünür; yönetici onaylayınca çalışmaya başlar.

## Toplu dağıtım

- **Microsoft Intune (Win32 uygulaması):** `.msi` dosyasını `.intunewin` olarak paketleyin.
  - Kurulum komutu: `msiexec /i BerOps-Agent-x64.msi /qn` (konsoldan inen dosya).
  - Kaldırma komutu: `msiexec /x {ÜrünKodu} /qn`.
  - Algılama kuralı: MSI ürün kodu.
- **Configuration Manager (SCCM/MECM):** Uygulama dağıtım türü olarak aynı komut satırı.
- **Grup İlkesi:** Konsoldan inen dosyayı ağ paylaşımına koyup GPO yazılım yüklemesiyle atayın; dönüşüm (`.mst`) gerekmez. Paylaşımı yalnızca bilgisayar hesapları okuyabilsin.

Aynı kayıt anahtarını birçok makinede kullanabilirsiniz. Kullanım sınırı ve geçerlilik süresi konsoldan belirlenir.

## Dosyalar ve servis

| Yol | İçerik |
|---|---|
| `C:\Program Files\BerOps\Agent\berops-agent.exe` | Ajan |
| `C:\ProgramData\BerOps\Agent\` | Yapılandırma, ajan sertifikası ve anahtarı, iş günlüğü, `logs\` |

- Servis hata verirse 60 saniye sonra kendiliğinden yeniden başlar.
- Durum: `berops-agent.exe status`.
- Tanılama envanteri: `berops-agent.exe inventory -full`.

## Güncelleme ve kaldırma

> **Önce sunucu, sonra ajan.** Yeni ajan eski sunucuyla çalışmaz (1.9.0 ajanı için sunucu da 1.9.0 olmalıdır). / **Server first, then agents.** A 1.9.0 agent needs a 1.9.0 server.

- **Konsoldan güncelleme (1.3 ve üstü ajanlar):** Sunucuyu yükselttikten sonra **Makineler** listesinde makineleri seçip **Ajanı güncelle** deyin; güncel paketi sunucu kütüphaneye kendisi ekler. Ajan MSI'ı kendisi kurar ve yeniden başlar; sonucu yeni sürüm bildirir. `agents.manage` izni gerekir. 1.3 öncesi ajanlar bir kez elle (veya GPO ile) yükseltilmelidir.
- **Elle güncelleme:** Yeni MSI'ı aynı şekilde kurun. Kimlik ve yapılandırma korunur, ajan yeniden kayıt yapmaz.
- **Kaldırma:** Programlar ve Özellikler'den ya da `msiexec /x BerOps-Agent-x64.msi /qn` ile. Servis, program dosyaları ve `C:\ProgramData\BerOps\Agent` (kimlik, günlükler) silinir; iz kalmaz. Makine konsolda çevrimdışı görünür ve oradan silinebilir.

Kaldırma için yerel yönetici yetkisi gerekir.

### Kaldırma koruması

Konsolda **Ayarlar → Ajan → Kaldırma koruması** açıksa ajan yalnızca kodla kaldırılabilir:

```powershell
msiexec /x BerOps-Agent-x64.msi /qn UNINSTALLCODE=<kod>
```

- Kod yanlışsa veya verilmezse kaldırma geri alınır; ajan çalışmaya devam eder. Kod MSI günlüğüne yazılmaz.
- Programlar ve Özellikler'de kod girilecek bir pencere yoktur; bu yüzden kaldırma oradan reddedilir.
- Yükseltmede (elle veya konsoldan) kod istenmez.
- Koruma ayarı ajana heartbeat ile ulaşır; çevrimdışı makinede son bilinen ayar geçerlidir.
- Yerel yönetici dosyaları elle silerek korumayı aşabilir; koruma kazara veya kullanıcı kaynaklı kaldırmayı önlemek içindir. Bkz. [varsayimlar.md](varsayimlar.md) 11.4.

## Ağ

Ajan yalnızca sunucuya (veya relay'e) **giden** HTTPS bağlantısı kurar (TCP 52311). Ajanda gelen bağlantı için port açılmaz. Paket indirmeleri sunucudaki istemci başına hız sınırına uyar.

## Sorun giderme

| Belirti | Kontrol |
|---|---|
| Makine konsolda görünmüyor | `logs\agent.log` dosyasında `kayıt başarısız` satırları. Ağ, `SERVER` adresi ve kayıt anahtarının süresi. |
| `sertifika parmak izi uyuşmuyor` | `CAHASH` değeri yanlış ya da araya giren bir vekil sunucu TLS'i açıyor. |
| Eksik yamalar boş | Windows Update servisi (`wuauserv`) devre dışı mı? Çevrim dışı tarama seçiliyse `wsusscn2.cab` sunucuda var mı? |
| Yama dağıtımı başarısız | Aksiyon detayında hedefin çıktısı. WSUS veya Windows Update erişimi gerekir; çıkış kodu 3010 "yeniden başlatma gerekli" anlamına gelir ve başarılı sayılır. |
