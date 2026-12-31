package assistant

import (
	"regexp"
	"slices"
	"strings"
)

var installerRestart = regexp.MustCompile(`\b3010\b`)

// verified, küçük modelin yanlış aktardığı ürün sınırlarını sabit metinle yanıtlar.
func verified(question string) (string, bool) {
	q := fold(question)
	switch {
	case strings.Contains(q, "hedef-adim") || strings.Contains(q, "en fazla kac adim") || strings.Contains(q, "adim siniri"):
		return "Bir toplu pakette en fazla 20 adım olabilir. Tek gönderimde hedef sayısı × adım sayısı en fazla 20.000 olabilir; örneğin 10 adımlı paket en çok 2.000 makineye gönderilir.", true
	case strings.Contains(q, "adim") && strings.Contains(q, "basarisiz") && strings.Contains(q, "devam"):
		return "Toplu pakette ilgili adımın \"Bu adım başarısız olsa da devam et\" kutusunu işaretleyin. İşaretlenmezse sonraki adımlar yalnızca o makinede çalışmaz; diğer makineler etkilenmez.", true
	}
	return "", false
}

const restartNote = "Windows Installer 3010: Kurulum başarılı, yeniden başlatma gerekiyor. Bu kod yeniden başlatmanın gerçekleştiğini göstermez. Aksiyon ayrıntısından hedefi kontrol edin; aynı paketi yeniden göndermek yerine uygun bakım penceresinde yeniden başlatmayı planlayın."

// guideEntry sürümle birlikte gözden geçirilen tek bir ürün bilgisidir. ask, tam eşleşince
// modele gitmeden yanıtlanan soruları taşır. Metinler tek satırdır.
type guideEntry struct{ id, ask, askEN, tr, en string }

var guideEntries = []guideEntry{
	{"pencere-kucult", "aksiyon penceresini küçültürsem gönderim iptal olur mu|aksiyon penceresini küçültünce ne olur", "does minimizing action window cancel job",
		"Hayır: gönderilmiş iş sunucuda sürer, pencereden etkilenmez; durumunu İşler sayfasından izleyin. Henüz göndermediyseniz pencereyi geri açıp Özet sekmesinden göndermeniz gerekir; oraya kadar iş oluşmaz.",
		"No: a submitted job keeps running on the server regardless of the window; follow it under Jobs. If you have not sent it yet, reopen the window and send from Summary; no job exists until then."},
	{"canli-durum", "makine çevrimdışı|kaç makine çevrimdışı|çevrimdışı makineler|kaç makine çevrimiçi|çevrimiçi makineler", "how many machines are offline|offline machines",
		"BerAI canlı verileri göremez. Çevrimiçi ve çevrimdışı makine sayısı Genel bakış sayfasındadır; tek tek durumlar ve son görülme zamanı Makineler listesinde görünür. Çevrimdışı makinede BerOpsAgent hizmetini ve sunucunun TCP 52311 portuna erişimi denetleyin.",
		"BerAI cannot see live data. Online and offline counts are on the Overview page; individual states and last-seen times are in the Machines list. On an offline machine check the BerOpsAgent service and access to TCP 52311."},
	{"platform", "berops linux makineleri yönetir mi|desteklenen işletim sistemleri|linux desteği|macos desteği|hangi windows sürümleri destekleniyor", "supported operating systems|linux support",
		"BerOps ajanı Windows 10/11, Windows Server 2016 ve üstü (x64) ile macOS'ta çalışır. Linux makineler yönetilmez; yalnız BerOps sunucusu ve relay Linux'ta çalışabilir.",
		"The agent runs on Windows 10/11, Windows Server 2016+ (x64) and macOS. Linux machines are not managed; only the server and relay can run on Linux."},
	{"lisans", "lisans ücreti|berops lisansı|berops ücretli mi", "berops license",
		"BerOps Apache 2.0 lisansıyla dağıtılır. BerOps ile kurduğunuz uygulamaların lisansı ayrıdır; ücretli bir ürünü dağıtmak lisans sağlamaz.",
		"BerOps is distributed under Apache 2.0. Applications you deploy keep their own licenses; deploying a paid product does not license it."},
	{"robocopy-mir", "robocopy mir parametresi|robocopy mir ne yapar|robocopy mir", "robocopy mir option",
		"robocopy /MIR hedefi kaynağın aynası yapar: /E ile alt klasörleri kopyalar ve kaynakta olmayan dosya ve klasörleri hedeften SİLER (/PURGE). Yanlış hedef veri kaybettirir; önce /L ekleyerek yalnız listeleyin. Silme istemiyorsanız /E kullanın. 0–7 çıkış kodları başarı, 8 ve üstü hatadır.",
		"robocopy /MIR mirrors the source: it copies subfolders (/E) and DELETES anything in the target that is not in the source (/PURGE). A wrong target loses data; preview with /L. Use /E if you do not want deletion. Exit codes 0–7 are success, 8+ are errors."},
	{"errorlevel", "errorlevel|errorlevel nedir|cmd betiğinde errorlevel kullan|errorlevel nedir cmd betiğinde nasıl kullanılır|çıkış kodunu denetle|lastexitcode", "errorlevel|exit code in cmd",
		"ERRORLEVEL, CMD'de son komutun çıkış kodudur; 0 genellikle başarıdır. \"if errorlevel 1\" kodun 1 veya daha büyük olduğunu, \"if %ERRORLEVEL% EQU 0\" tam eşitliği sınar. Betiği belirli kodla bitirmek için \"exit /b 5\" yazın. PowerShell'de dış programın kodu $LASTEXITCODE değişkenindedir. BerOps komut işinde yalnız 0 başarılı sayılır.",
		"ERRORLEVEL is the exit code of the last command in CMD; 0 usually means success. \"if errorlevel 1\" tests for 1 or higher, \"if %ERRORLEVEL% EQU 0\" for equality. End a script with \"exit /b 5\". In PowerShell use $LASTEXITCODE. BerOps command jobs treat only 0 as success."},
	{"paket-gonder", "paket gönder|paket nasıl gönderilir|paket dağıt|program dağıt|uygulama gönder|aksiyon penceresi|aksiyon penceresi sekmeleri|makinelere paket gönder", "deploy package|send package|action window tabs",
		"Paket gönderimi küçültülebilir aksiyon penceresinde yapılır: İçerik sekmesinde kütüphanedeki paketi seçin, Hedef sekmesinde makineleri, grupları veya Tüm filo'yu belirleyin, Zamanlama ve yürütme sekmesinde başlangıcı ve bakım penceresini ayarlayın, Kullanıcı bildirimi sekmesinde isteğe bağlı geri sayımı yazın, Özet sekmesinde denetleyip gönderin. Paket Windows veya macOS'a özeldir; platformu uymayan hedefe gönderilemez.",
		"Packages are sent from the minimizable action window: choose the package on the Content tab, machines, groups or the whole fleet on Targets, start time and maintenance window on Schedule and execution, an optional countdown on User notification, then review and send on Summary. A package only goes to machines of its own platform."},
	{"bildirim", "kullanıcıya bildirim gönder|bildirim gönder|bilgilendirme notu gönder|bilgilendirme notu|rdp ile bağlı kullanıcı bildirimi görür mü|rdp kullanıcısına bildirim|işlem yapmadan mesaj gönder|bildirim nasıl gönderilir|kullanıcılara mesaj gönder|kullanıcıya mesaj gönder", "send notification to users|send notice",
		"Yalnız mesaj göndermek için İşler > Yeni aksiyon > Toplu paket bölümünde Bilgilendirme notu adımı ekleyin, en fazla 500 karakterlik mesajı yazın, hedefi seçip gönderin. Kullanıcının 15 dakika içinde onaylaması gerekir. Windows MSI ajanı ve etkin konsol oturumu şarttır; RDP oturumu ve macOS desteklenmez.",
		"To send only a message, open Jobs > New action > Bundle, add a Notice step, write up to 500 characters, pick targets and send. The user must acknowledge within 15 minutes. It needs the Windows MSI agent and an active console session; RDP and macOS are not supported."},
	{"geri-sayim", "kurulum öncesi geri sayım|kurulumdan önce kullanıcıya haber ver|kurulum bildirimi|kurulum öncesi bildirim|kullanıcı bildirimi sekmesi", "countdown before install|install notification",
		"Paket kurulumundan önce uyarmak için aksiyon penceresinin Kullanıcı bildirimi sekmesinde geri sayımı açın: 10–3600 saniye ve en fazla 500 karakter. Pencere dosya indikten sonra, kurulumdan hemen önce çıkar; kullanıcı Şimdi başlat diyebilir. İsterseniz 0–5 erteleme hakkı verin (her biri 1–240 dakika). Süre dolunca veya haklar bitince kurulum başlar; pencereyi kapatmak kurulumu iptal etmez. Ertelemeli kurulum 1.8.0'dan yeni ajan gerektirir. Bildirimli gönderimde otomatik yeniden deneme kapalıdır.",
		"To warn before an install, turn on the countdown on the User notification tab: 10–3600 seconds and up to 500 characters. It appears after the download, right before installing, with a Start now button. You can allow 0–5 deferrals of 1–240 minutes each. The install starts when the countdown ends or no deferrals remain; closing the window does not cancel it. Deferrable installs need an agent newer than 1.8.0. Automatic retry is off for notified jobs."},
	{"erteleme", "yeniden başlatmayı ertele|yeniden başlatma nasıl ertelenir|erteleme hakkı ver|kullanıcı yeniden başlatmayı ertelesin|kaç kez ertelenebilir|erteleme sayısı|erteleme süresi", "defer restart|how many times can restart be deferred",
		"Yeniden başlatmada erteleme hakkı, toplu paketteki Yeniden başlatma adımında verilir: geri sayım 60–3600 saniye, erteleme 0–5 kez, her erteleme 1–240 dakika. Zorlama seçilmemişse süre dolunca işlem yapılmaz. Toplam bekleme aksiyonun geçerlilik süresinden kısa olmalıdır.",
		"Deferral is set on the Restart step of a bundle: countdown 60–3600 seconds, 0–5 deferrals of 1–240 minutes each. Without force, nothing happens when time runs out. The total wait must be shorter than the job's validity."},
	{"zorlama", "yeniden başlatmayı zorla|zorunlu yeniden başlat|zorlama ne yapar", "force restart",
		"Yeniden başlatma adımındaki zorlama seçeneği, geri sayım ve ertelemeler bitince makineyi kullanıcı onayı olmadan yeniden başlatır; kaydedilmemiş veri kaybolabilir. Varsayılan olarak kapalıdır, machines.manage izni ister ve Yeniden gönder ile kopyalanmaz.",
		"Force on the Restart step restarts the machine without consent once the countdown and deferrals end; unsaved work may be lost. It is off by default, needs machines.manage and is not copied by Resubmit."},
	{"yeniden-baslatma", "bilgisayarı yeniden başlat|makineyi yeniden başlat|konsoldan yeniden başlat|yeniden başlatma gönder|makineleri yeniden başlat|yeniden başlatma nasıl planlanır|yeniden başlatma bekleyen makineler", "restart machine from console|schedule restart",
		"Tek makine için makine sayfasındaki Yeniden başlat düğmesini, 3010 sonrası bekleyenler için aksiyon ayrıntısındaki Yeniden başlat düğmesini kullanın; süre 0–1440 dakikadır. Kullanıcıya erteleme hakkı vermek için toplu pakete Yeniden başlatma adımı ekleyin. İşin başarılı olması isteğin kabul edildiğini gösterir, makinenin açıldığını kanıtlamaz.",
		"Use Restart on the machine page for one machine, or on the job details for machines waiting after 3010; the delay is 0–1440 minutes. Add a Restart step to a bundle to allow deferral. Success means the request was accepted, not that the machine came back."},
	{"toplu-paket", "toplu paket|toplu paket oluştur|toplu paket nedir|birden çok işi sırayla çalıştır|birden fazla paketi sırayla kur|adım ekle|adım sırasını değiştir|adımları sırala", "create bundle|what is bundle|change step order",
		"İşler > Yeni aksiyon > Toplu paket: paket, yama, CMD, PowerShell, Bilgilendirme notu ve Yeniden başlatma adımlarını tek gönderimde birleştirir. En fazla 20 adım ve 20.000 hedef × adım. Sırayı yukarı/aşağı düğmeleriyle değiştirin. Adımlar her makinede sırayla çalışır; bir adım başarısız olursa o makinede sıra durur, sürmesi için adımda devam seçeneğini işaretleyin.",
		"Jobs > New action > Bundle combines package, patch, CMD, PowerShell, Notice and Restart steps in one submission: up to 20 steps and 20,000 target × steps. Reorder with the up/down buttons. Steps run in order per machine; a failure stops that machine unless the step is set to continue."},
	{"sablon", "şablon dışa aktar|şablon indir|şablon yükle|toplu paketi şablon olarak kaydet|şablon içe aktar|şablon kaydet|şablon", "export template|import template|save bundle as template",
		"Toplu paket düzenleyicisinde Şablonu indir düğmesi adı ve adımları JSON dosyasına kaydeder; Şablon seç ile geri yükleyip Adımlara ekle deyin. Hedefler kaydedilmez. Komutlar dosyada açık metindir, sır yazmayın. Paket kimlikleri yalnız aynı sunucuda geçerlidir.",
		"In the bundle editor, Download template saves the name and steps to JSON; load it with Choose template, then Append. Targets are not saved. Commands are plain text, so keep secrets out. Package IDs only work on the same server."},
	{"resubmit", "yeniden gönder|yeniden gönder ne yapar|işi yeniden gönder|baseline tekrar gönder|aynı işi tekrar gönder|eski aksiyonu tekrar gönder|başarısız işi yeniden gönder", "resubmit|resubmit job|resend job",
		"İşler listesinde işi açıp Yeniden gönder düğmesine basın: tekil iş veya tüm paket adımları yeni bir taslağa kopyalanır. Hedefler, takvim ve onay taşınmaz; hedefleri yeniden seçip gönderirsiniz, geçmiş kayıt değişmez. Yeniden gönder paket, yama, CMD/PowerShell ve bildirimli işlerde bulunur; macOS kabuk komutunda yoktur.",
		"Open the job under Jobs and press Resubmit: the single job or all bundle steps are copied into a new draft. Targets, schedule and approval are not carried over; the old record is unchanged. It is available for package, patch, CMD/PowerShell and notified jobs."},
	{"iyilestirme", "iyileştirme|iyileştirme ekranı|iyileştirme nasıl yapılır|eski uygulamaları güncelle|düzelt düğmesi|güvenlik açığını kapat|açıkları kapat", "remediation|fix vulnerability|remediate vulnerabilities",
		"Güvenlik > İyileştirme, eski uygulamaları ve eksik güncellemeleri önceliğe göre sıralar. Satırdaki Düzelt gönderim formunu açar; hedefi, bakım penceresini ve kademeyi denetleyip gönderin. Aynı paket bir makinede iki kez başarısız olursa o makineye otomatik gönderilmez.",
		"Security > Remediation ranks outdated apps and missing updates. Fix opens the deployment form; check the target, maintenance window and rollout, then send. A package that failed twice on a machine is not sent there automatically again."},
	{"politika", "iyileştirme politikası|otomatik iyileştirme|otomatik iyileştirme politikası oluştur|güncellemeleri otomatik gönder", "remediation policy|automatic remediation",
		"Güvenlik > İyileştirme sayfasındaki Politikalar bölümünde kapsamı, tetikleyiciyi, pilotu ve bakım penceresini ayarlayın. Hazır politika kapalı gelir; siz açmadan hiçbir makineye otomatik gönderim yapılmaz. Açık politikalar 10 dakikada bir çalışır. remediation.manage izni gerekir.",
		"Set scope, trigger, pilot and maintenance window under Policies on Security > Remediation. The built-in policy is off; nothing is sent automatically until you enable it. Enabled policies run every 10 minutes and need remediation.manage."},
	{"yama", "yama dağıt|yama dağıtımı|yama gönder|windows güncellemesi gönder|güncelleme dağıt|eksik yamaları dağıt|eksik yamaları gönder", "deploy patch|deploy patches|deploy windows updates",
		"Güvenlik > Yamalar sayfasında güncellemeleri seçip Dağıtımı başlat deyin; yalnız güncellemesi eksik makineler hedeflenir. Windows ve macOS aynı aksiyonda gönderilemez. Kademeli dağıtım ve bakım penceresi varsayılan olarak açıktır. 3010 başarılı sayılır ve makine kendiliğinden yeniden başlatılmaz.",
		"On Security > Patches select updates and press Start deployment; only machines missing them are targeted. Windows and macOS cannot be mixed. Rollout and maintenance window are on by default. 3010 counts as success and machines are not restarted automatically."},
	{"3010", "çıkış kodu 3010|3010 kodu|1641 kodu|yeniden başlatma bekliyor etiketi", "exit code 3010",
		"Windows Installer 3010 başarılı kurulum ve yeniden başlatma gereksinimidir; makine kendiliğinden yeniden başlatılmaz. Aksiyon ayrıntısında hedefin Yeniden başlatma bekliyor etiketine bakın; paketi tekrar göndermeyin, uygun zamanda yeniden başlatmayı planlayın.",
		"Windows Installer 3010 means the install succeeded and a restart is required; the machine is not restarted automatically. Check the restart-pending tag in job details and schedule a restart instead of sending again."},
	{"komut", "komut çalıştırma aksiyonu|makinelere komut gönder|toplu komut gönder|birden çok makinede komut çalıştır|powershell komutu gönder|komut gönder", "run command on machines|send command to machines",
		"İşler > Yeni aksiyon > Komut çalıştırma: kabuğu seçin, komutu yazın veya BerAI'dan taslak isteyin, hedefi seçip gönderin. Komut Windows'ta SYSTEM, macOS'ta root yetkisiyle çalışır ve metni denetim kaydına yazılır; sır yazmayın. actions.run_command izni gerekir. Yalnız çıkış kodu 0 başarılı sayılır.",
		"Jobs > New action > Run command: choose the shell, write the command or ask BerAI for a draft, pick targets and send. It runs as SYSTEM on Windows and root on macOS, and its text is audited, so keep secrets out. Needs actions.run_command. Only exit code 0 counts as success."},
	{"berai", "berai nedir|berai ne yapar|berai komut çalıştırır mı|hangi yapay zeka modelini kullanıyorsun|hangi modelsin|berai verilerimi nereye gönderir|sen kimsin", "what is berai|does berai run commands|who are you",
		"BerAI, BerOps'un yerel yardımcısıdır: ürün sorularını yanıtlar, CMD ve PowerShell taslağı hazırlar. Komut çalıştırmaz ve makine verilerinizi görmez. Yalnız yazdığınız metin sunucudaki yerel modele iletilir. Taslağı siz inceler ve gönderirsiniz.",
		"BerAI is the local BerOps helper: it answers product questions and drafts CMD and PowerShell. It runs nothing and cannot see your machine data. Only your typed text goes to the local model on the server. You review and send drafts."},
	{"kademeli", "kademeli dağıtım|kademeli dağıtım nedir|pilot dağıtım|pilot halka|önce pilot gruba gönder|sonraki aşamayı başlat|sonraki aşama ne zaman açılır|halkalar", "staged rollout|pilot rollout|next stage",
		"Kademeli dağıtımda Pilot %10'u hemen, kalan %90'ı 24 saat sonra; Halkalar %5'i hemen, %25'i 1 gün, %70'i 3 gün sonra gönderir. Sonraki aşama; gecikme dolunca, açılmış hedeflerin en az yarısı sonuçlanınca ve başarı oranı eşikteyse (Pilot %90, Halkalar %95) açılır. Beklemeden açmak için iş ayrıntısında Sonraki aşamayı başlat düğmesini kullanın.",
		"In a staged rollout, Pilot sends 10% now and 90% after 24 hours; Rings send 5% now, 25% after 1 day and 70% after 3 days. The next stage opens when its delay has passed, at least half of released targets finished and the success rate meets the threshold (Pilot 90%, Rings 95%). Use Start next stage to open it manually."},
	{"duraklatma", "kademeli dağıtım neden duraklatıldı|dağıtım duraklatıldı|kademeli dağıtım duraklatıldı|duraklatılan dağıtımı sürdür", "why was rollout paused|rollout paused",
		"Başarı oranı eşiğin altına düşerse kademeli dağıtım duraklatılır ve nedeni iş ayrıntısında yazar. Başarısız hedeflerin çıktısını inceleyin; sorun giderildiyse Sonraki aşamayı başlat ile sürdürün, değilse işi iptal edin.",
		"A rollout pauses when the success rate drops below the threshold; the reason is in the job details. Review failed targets, then continue with Start next stage or cancel the job."},
	{"bakim", "bakım penceresi|bakım penceresi oluştur|bakım penceresi tanımla|bakım penceresi nasıl eklenir|mesai dışında kur|hafta sonu kur|paketi sadece hafta sonu gece kur|bakım penceresine uy|gece kurulum yap", "maintenance window|create maintenance window",
		"Pencereyi Ayarlar > Bakım pencereleri > Yeni pencere ile gün, başlangıç, süre (15 dakika–24 saat), saat dilimi ve isteğe bağlı OU ile tanımlayın. Gönderirken Bakım penceresine uy seçeneğini işaretleyin; işaretlenmeyen işler etkilenmez. Makineye uyan etkin pencere yoksa iş hemen verilir. İş beklerken geçerlilik süresi işler, süreyi pencereyi kapsayacak kadar uzun seçin.",
		"Define windows in Settings > Maintenance windows > New window: days, start, length (15 minutes–24 hours), time zone and optional OU. Tick Respect maintenance window when sending; other jobs are unaffected. With no matching window the job is delivered immediately. Validity keeps running while waiting, so make it long enough."},
	{"onay", "dört göz onayı|komut onayı|komut onayını aç|onay bekliyor ne demek|aksiyonu kim onaylar|komutu onayla|kendi komutumu onaylayabilir miyim", "command approval|four eyes approval|who approves commands",
		"Ayarlar > Aktarım ayarları sayfasında Komut aksiyonları dört göz onayı gerektirsin açıksa komutlar Onay bekliyor durumunda başlar. actions.approve izni olan başka bir yönetici iş ayrıntısından onaylar; oluşturan kişi kendi komutunu onaylayamaz. Onay yalnız komut işleri içindir ve açıkken canlı terminal kullanılamaz.",
		"When four-eyes approval is on in Settings > Transfer settings, commands start as Pending approval. Another administrator with actions.approve approves them in job details; the creator cannot. It only applies to command jobs, and the live terminal is unavailable while it is on."},
	{"zamanlama", "aksiyonu zamanla|ileri tarihe planla|başlangıç zamanı|gönderimi zamanla|zamanlama sekmesi|yarın gece başlat", "schedule action|schedule deployment",
		"Aksiyon penceresinin Zamanlama ve yürütme sekmesinde Başlangıç zamanı seçin; en çok 30 gün sonrası verilebilir. Boşsa iş hemen başlar. Geçerlilik ve kademe gecikmeleri bu zamandan sayılır. Yalnız belirli saatlerde çalışması için ayrıca Bakım penceresine uy seçeneğini işaretleyin.",
		"Pick a start time on the Schedule and execution tab, up to 30 days ahead; empty means now. Validity and stage delays count from that time. To limit it to certain hours, also respect the maintenance window."},
	{"yeniden-deneme", "otomatik yeniden deneme|başarısız hedefi yeniden dene|yeniden deneme sayısı", "automatic retry|retry failed targets",
		"Gönderim seçeneklerindeki Yeniden deneme, başarısız hedefi 1–1440 dakika arayla en çok 5 kez dener; varsayılan kapalıdır. İptal edilen ve süresi dolan hedefler denenmez. Kullanıcı bildirimli işlerde kapalıdır.",
		"Retry repeats failed targets up to 5 times, 1–1440 minutes apart; it is off by default. Cancelled and expired targets are not retried, and it is off for notified jobs."},
	{"gecerlilik", "süresi doldu ne demek|geçerlilik süresi|aksiyon geçerlilik süresi|makine kapalıysa ne olur|kapalıyken gönderilen paket|bilgisayar kapalıyken gönderilen paket|kapalı makineye paket gönder|çevrimdışı makineye gönder", "job validity|what does expired mean",
		"Geçerlilik süresi (varsayılan 72 saat, 1–720 saat) içinde çevrimiçi olan makine işi alır; almayan hedef Süresi doldu olur. Çevrimdışı makine bağlanınca iş kendiliğinden başlar. Süresi dolanlar için işi Yeniden gönder ile yeni hedeflerle gönderin.",
		"A machine that comes online within the validity (72 hours by default, 1–720) receives the job; otherwise the target becomes Expired. Use Resubmit for expired targets."},
	{"durumlar", "iş durumları|hedef durumları|işin sonucunu gör|komut çıktısını gör|aksiyon neden başarısız|iş neden başarısız oldu|bekliyor ne demek", "job status|see command output|why did job fail",
		"İşler listesinden işi açın: her hedefin durumu (Bekliyor, İndiriliyor, Çalışıyor, Başarılı, Başarısız, İptal, Süresi doldu), çıkış kodu ve Çıktıyı göster ile standart ve hata çıktısı görünür. BerAI canlı işleri göremez; başarısızlığın nedeni bu çıktıdadır.",
		"Open the job under Jobs: each target shows its state, exit code and, via Show output, standard and error output. BerAI cannot see live jobs; the failure reason is in that output."},
	{"iptal", "işi iptal et|aksiyonu iptal et|yanlış paket gönderdim nasıl durdururum|yanlış pakete gönder dedim nasıl durdururum|yanlış paket gönderdim|gönderimi durdur|dağıtımı durdur", "cancel job|cancel action|stop deployment",
		"İşler listesinden işi açıp İptal et deyin. Henüz başlamamış hedefler çalıştırılmaz; başlamış kurulum geri alınmaz.",
		"Open the job under Jobs and press Cancel. Targets that have not started will not run; started installs are not rolled back."},
	{"hedef-filtre", "hedef makineleri filtrele|makineleri filtrele|modele göre makine filtrele|modele göre makine seç|üreticiye göre makine seç|çevrimiçi makineleri seç|filtreye uyan tüm makineleri seç|filtreye uyan makineleri seç|oturumu açık makineleri seç|oturumu açık olmayan makineleri seç|makine tablosu filtreleri|filtreyi değiştirirsem seçtiğim makineler kaybolur mu|filtre değişince seçim kaybolur mu|belirli marka makinelere paket gönder|sadece hp marka laptoplara paket gönder", "filter target machines|select all machines matching filter|select online machines|filter machines by model",
		"Hedef sekmesindeki makine tablosunda ad, IP, kullanıcı, model veya seri no arayın; hızlı filtreler (Çevrimiçi, Çevrimdışı, Kullanıcı oturumu açık, Oturum yok, Yeniden başlatma bekliyor, Son 24 saatte rapor veren) ile işletim sistemi, üretici, model, etiket, grup ve son rapor listelerini birlikte kullanın. Filtreye uyan makinelerin tümünü seç düğmesi bütün sayfaları kapsar ve en fazla 10.000 makine alır; paket platformuna uymayanlar seçilmez. Filtre değişince önceki seçim korunur; Seçimi temizle ile sıfırlanır. Oturum bilgisi eski ajanlarda Bilinmiyor görünür.",
		"In the machine table on the Targets tab search by name, IP, user, model or serial and combine quick filters (online, offline, user signed in, no session, restart pending, reported in 24 hours) with OS, manufacturer, model, tag, group and last report lists. Select all matching covers every page, up to 10,000 machines, and skips machines that do not fit the package platform. Changing the filter keeps your selection; Clear selection resets it. Older agents show the session as Unknown."},
	{"kurulum-ertele", "kurulumu ertele|kurulum ertelenebilir mi|kullanıcı kurulumu ertelesin|kullanıcı kurulumu erteleyebilir mi|kurulum kaç kez ertelenebilir|kurulum en fazla kaç kez ertelenebilir|kurulum bildiriminde erteleme|kurulum öncesi bildirimde erteleme hakkı ver|kurulumda erteleme hakkı ver|kullanıcı toplantıdaysa kurulumu sonraya bırakabilsin|eski ajanlı makinede erteleme çalışır mı|eski ajanda erteleme", "defer install|can user defer install|how many times can install be deferred",
		"Paket gönderirken Kullanıcı bildirimi sekmesinde geri sayımı açıp erteleme hakkı verin: 0–5 kez, her erteleme 1–240 dakika. Kullanıcı Ertele düğmesine basarsa pencere o süre sonunda yeniden çıkar; geri sayım dolarsa veya hak kalmazsa kurulum başlar, kullanıcı kurulumu iptal edemez. 1.8.0'dan yeni Windows ajanı ve etkin konsol oturumu gerekir; eski ajana ertelemeli iş gönderilmez, önce ajanı güncelleyin.",
		"When sending a package, turn on the countdown on the User notification tab and allow deferrals: 0–5 times, 1–240 minutes each. After Defer, the prompt returns when that time is over; the install starts when the countdown ends or no deferrals remain, and users cannot cancel it. It needs a Windows agent newer than 1.8.0 and an active console session; deferrable jobs are not given to older agents, so update them first."},
	{"komut-calisma", "komutun zaman aşımı|komut zaman aşımı|komut ne kadar sürebilir|betik hangi hesapla çalışır|komut hangi hesapla çalışır|betik zaman aşımı|komut aksiyonu 3010 döndü|komut aksiyonum 3010 döndü ve başarısız görünüyor neden|betik hkcu değerini neden kullanıcıda değiştirmiyor|gönderdiğim betik hkcu değerini neden kullanıcıda değiştirmiyor|betik kullanıcı ayarını değiştirmiyor", "command timeout|command job timeout|how long can command job run before it times out|which account runs script",
		"Komut aksiyonu Windows'ta SYSTEM hesabıyla ve ekransız çalışır; HKCU, %APPDATA% ve ağ sürücüleri oturum açan kullanıcının değil SYSTEM'in olur. Varsayılan zaman aşımı 60 dakikadır. Yalnız çıkış kodu 0 başarılı sayılır; 3010 dönen kurulum başarılı olsa da komut aksiyonunda başarısız görünür. Betikte 3010 kodunu 0'a çevirin veya MSI dosyasını paket olarak gönderin. Çıktının en fazla 64 KB'ı saklanır.",
		"A command job runs as SYSTEM without a screen on Windows, so HKCU, %APPDATA% and mapped drives belong to SYSTEM, not to the signed-in user. The default timeout is 60 minutes. Only exit code 0 counts as success; an install returning 3010 succeeded but shows as failed in a command job. Map 3010 to 0 in the script or send the MSI as a package. Up to 64 KB of output is kept."},
	{"hedef", "hedef seç|hedef sekmesi|hedef nasıl seçilir|tüm filoya gönder|gruba gönder|makine seç", "select target|send to group|send to whole fleet",
		"Hedef sekmesinde makine tablosunu filtreleyip satırları veya filtreye uyanların tümünü seçin, grup işaretleyin veya Tüm filo'yu seçin; üçü birleştirilebilir. Yalnız aktif ve yetki kapsamınızdaki makineler hedeflenir. Grup üyeleri gönderim anında belirlenir; sonradan giren makine eklenmez. Bir gönderimde en çok 10.000 makine olabilir.",
		"On the Targets tab filter the machine table and select rows or everything matching, tick groups or choose the whole fleet; they can be combined. Only active machines in your scope are targeted. Group members are resolved at submission. Up to 10,000 machines per submission."},
	{"grup", "grup oluştur|dinamik grup|dinamik grup oluştur|statik grup|gruba makine ekle|etiket ekle|makineye etiket ekle", "create group|dynamic group|add tag to machine",
		"Makineler > Gruplar sayfasında statik grup elle seçilen üyelerden, dinamik grup en çok 10 koşullu kuraldan oluşur; kaydetmeden önce Önizle ile bakın. Statik gruba Makineler listesinden Gruba ekle ile üye katın. Etiketler makine sayfasından eklenir, makine başına en çok 20.",
		"On Machines > Groups a static group holds hand-picked members and a dynamic group uses a rule of up to 10 conditions with Preview. Add members to static groups from the Machines list. Tags are added on the machine page, up to 20 each."},
	{"kutuphane", "paket yükle|kütüphaneye paket ekle|msi yükle kütüphane|paket kütüphanesi|exe paketi ekle", "upload package|package library",
		"Yazılım > Kütüphanem > Paket yükle ile MSI, EXE, PKG, DMG veya dosya + komut paketi ekleyin. MSI için sessiz kurulum komutu hazırdır; EXE için sessiz parametreyi siz yazarsınız (ör. \"{file}\" /S). MSI'da 0, 1641 ve 3010 başarılı sayılır. packages.upload izni gerekir.",
		"Use Software > My library > Upload package for MSI, EXE, PKG, DMG or file + command packages. MSI has a ready silent command; for EXE you provide it, e.g. \"{file}\" /S. For MSI 0, 1641 and 3010 are success. Needs packages.upload."},
	{"katalog", "hazır paketler|hazır paket kur|chrome kur|chrome tüm bilgisayarlara kur|programı tüm bilgisayarlara kur|uygulamayı tüm makinelere kur|chrome dağıt|katalogdan paket hazırla", "ready packages|package catalog",
		"Yazılım > Hazır paketler: Hazırla paketi indirip kütüphaneye ekler ve kimseye göndermez; Kur hedef seçtirir ve paket hazır olunca dağıtımı başlatır. İndirme yalnız sunucuda yapılır ve SHA-256 ile doğrulanır.",
		"Software > Ready packages: Prepare downloads to the library without sending; Install asks for targets and deploys when ready. Only the server downloads, verifying SHA-256."},
	{"ajan-kur", "ajan kur|ajan nasıl kurulur|ajan indir|yeni makine ekle|ajanı sessiz kur", "install agent|add new machine",
		"Makineler > Ajan kur sayfasından MSI veya PKG dosyasını indirip makinede çalıştırın; sunucu adresi ve kayıt anahtarı dosyanın içindedir. Sessiz kurulum: msiexec /i BerOps-Agent-x64.msi /qn. Dosyayı parola gibi koruyun. Makine bir iki dakikada listede görünür.",
		"Download the MSI or PKG from Machines > Install agent and run it; the server address and registration key are inside. Silent install: msiexec /i BerOps-Agent-x64.msi /qn. Protect the file like a password. The machine appears in a minute or two."},
	{"ajan-guncelle", "ajanı güncelle|ajan güncelleme|ajan sürümünü yükselt", "update agent|upgrade agent",
		"Makineler listesinde makineleri seçip Ajanı güncelle deyin veya İşler > Yeni aksiyon > Ajan güncellemesi türünü kullanın. 1.3 ve üstü ajan ve agents.manage izni gerekir; daha eski ajanlar bir kez elle yükseltilir. Sonucu yeniden başlayan ajan bildirir.",
		"Select machines and press Update agent, or use the Agent update action. Needs agent 1.3+ and agents.manage; older agents must be upgraded manually once. The restarted agent reports the result."},
	{"ajan-sorun", "makine görünmüyor|makine konsolda görünmüyor|ajan bağlanmıyor|ajan çevrimdışı görünüyor", "machine not showing|agent offline",
		"Makinede BerOpsAgent hizmetinin çalıştığını, sunucunun TCP 52311 portuna erişimi ve C:\\ProgramData\\BerOps\\Agent\\logs\\agent.log dosyasındaki kayıt başarısız satırlarını denetleyin. Kayıt anahtarının süresi dolmuş olabilir; onaylı kayıtta makine önce Onay bekliyor durumundadır.",
		"Check that the BerOpsAgent service runs, TCP 52311 to the server is reachable and agent.log under C:\\ProgramData\\BerOps\\Agent\\logs. The registration key may have expired, or the machine may be pending approval."},
	{"ajan-gunluk", "ajan günlüklerini iste|ajan günlüklerini al|ajan logu al", "request agent logs",
		"Makine sayfasında Ajan günlüklerini iste düğmesine basın; ajan günlüğünün son bölümü (yaklaşık 60 KB) iş çıktısı olarak gelir, komut çalıştırılmaz.",
		"Press Request agent logs on the machine page; the last ~60 KB arrives as job output and no command is run."},
	{"kanal", "eposta bildirimi|bildirim kanalı ekle|webhook ekle|teams bildirimi|slack bildirimi|eposta bildirimi kur", "email notifications|add webhook|notification channel",
		"Yönetici bildirimleri Ayarlar > Bildirimler > Yeni kanal ile e-posta veya webhook (Teams, Slack, genel JSON) olarak eklenir; olayları seçip Dene ile sınayın. Bunlar kullanıcı ekranında çıkan Bilgilendirme notundan farklıdır. settings.write izni gerekir.",
		"Administrator alerts are added in Settings > Notifications > New channel as email or webhook (Teams, Slack, JSON); choose events and press Test. They differ from on-screen notices. Needs settings.write."},
	{"rapor", "rapor al|rapor indir|zamanlanmış rapor|rapor zamanla|raporu epostayla gönder", "download report|scheduled report",
		"Raporlar sayfasından uyumluluk, güvenlik açığı, eksik yama ve uygulama envanteri raporları PDF, Excel veya CSV olarak indirilir. Düzenli gönderim Ayarlar > Bildirimler > Zamanlanmış raporlar bölümünden e-posta kanalıyla kurulur.",
		"Download compliance, vulnerability, missing patch and app inventory reports as PDF, Excel or CSV from Reports. Schedule them by email in Settings > Notifications."},
	{"hiz", "hız sınırı|indirme hızını sınırla|bant genişliği sınırı|bant genişliği", "bandwidth limit|limit download speed",
		"Ayarlar > Aktarım ayarları: istemci başına sınır (varsayılan 10 Mbps), toplam sunucu çıkışı ve saat bazlı profiller. Aksiyonda yalnız daha düşük bir değer verilebilir.",
		"Settings > Transfer settings: per-client limit (10 Mbps by default), total server output and time-based profiles. A job can only lower the limit."},
	{"terminal", "canlı terminal|uzak terminal aç|terminal aç|uzaktan yönetim|uzaktan yönetimi aç", "live terminal|remote terminal|remote management",
		"Önce Ayarlar > Uzaktan yönetim açılır, sonra makine sayfasındaki Terminal düğmesi kullanılır. Kabuk SYSTEM yetkisiyle açılır, oturum kaydedilir. 1.4 ve üstü ajan ile remote.terminal izni gerekir; dört göz onayı açıkken terminal kapalıdır.",
		"Enable Settings > Remote management, then use Terminal on the machine page. The shell runs as SYSTEM and is recorded. Needs agent 1.4+ and remote.terminal; it is unavailable while command approval is on."},
	{"roller", "roller|kim komut çalıştırabilir|teknisyen ne yapabilir|teknisyen komut gönderebilir mi|teknisyen powershell komutu gönderebilir mi|yetkiler|kullanıcı yetkileri|salt okunur rolü", "roles|what can technician do|user permissions",
		"Admin tüm işlemleri yapar. Teknisyen yalnız kütüphanedeki paketleri gönderir; komut yazamaz, yama dağıtamaz, paket yükleyemez. Salt Okunur ekranları görür ve rapor alır. Teknisyen ve Salt Okunur kullanıcılar OU ile sınırlanabilir. Roller Ayarlar > Kullanıcılar sayfasından verilir.",
		"Admin can do everything. Technician only sends library packages: no commands, patches or uploads. Read-only sees screens and exports reports. Technician and Read-only can be limited by OU. Assign roles in Settings > Users."},
	{"kaldirma-koruma", "kaldırma koruması|ajan kaldırma kodu|ajanı kaldır", "uninstall protection|uninstall agent",
		"Ajan Programlar ve Özellikler'den veya msiexec /x BerOps-Agent-x64.msi /qn ile kaldırılır. Ayarlar > Ajan sayfasında kaldırma koruması açıksa komuta UNINSTALLCODE eklenmelidir; kodu yalnız yöneticiniz verir. Yükseltme kod istemez.",
		"Uninstall the agent from Programs and Features or with msiexec /x BerOps-Agent-x64.msi /qn. With uninstall protection on, UNINSTALLCODE is required and only your administrator has it. Upgrades need no code."},
	{"yedek", "berops yedeği|berops yedekle|sunucuyu yedekle|berops yedek al", "backup berops|back up server",
		"PostgreSQL veritabanını pg_dump ile, sunucuda C:\\ProgramData\\BerOps\\Server\\data klasörünü dosya olarak yedekleyin. data\\pki kaybolursa tüm ajanların yeniden kurulması gerekir.",
		"Back up PostgreSQL with pg_dump and the C:\\ProgramData\\BerOps\\Server\\data folder. If data\\pki is lost, every agent must be reinstalled."},
}

var guides = func() *index {
	topics := make([]topic, 0, len(guideEntries))
	for i := range guideEntries {
		t := newTopic(guideEntries[i].id, guideEntries[i].ask, guideEntries[i].askEN)
		t.guide = &guideEntries[i]
		topics = append(topics, t)
	}
	return newIndex(topics)
}()

func (h hit) guideReply() Reply {
	g := h.topic.guide
	return Reply{Text: pick(h.english, g.tr+"\n\nKaynak: Yerel rehber · ", g.en+"\n\nSource: Local guide · ") + g.id}
}

// guide soruya en yakın rehber maddelerini "kimlik: metin" satırları olarak döner.
func guide(question string) string {
	var lines []string
	for _, h := range guides.search(analyze(question), 0.2, 5) {
		lines = append(lines, h.topic.id+": "+h.topic.guide.tr)
	}
	return strings.Join(lines, "\n")
}

var shellWords = regexp.MustCompile(`\b(powershell\w*|cmd|cmdlet\w*|komut istemi\w*|komut satiri\w*|betik\w*|script\w*|[a-z]+-[a-z]+ (komut|parametre|cmdlet)\w*|(hangi|bir|icin|gereken) komut\w*|komut(u|unu)? (nedir|ne|yaz|ver)\w*|command line|command to|which command|robocopy|netsh|dism|sfc|schtasks|icacls|xcopy|taskkill|get-\w+|set-\w+|chkdsk|ipconfig|netstat)\b`)
var productWords = regexp.MustCompile(`\b(berops\w*|aksiyon\w*|konsol\w*|makinelere|filo\w*|onay\w*|toplu paket\w*|gonder\w*|isler|sayfa\w*|ekran\w*)\b`)

// shellQuestion sorunun üründen çok kabukla ilgili olduğunu bildirir.
func shellQuestion(a analysis) bool {
	return shellWords.MatchString(a.text) && !productWords.MatchString(a.text)
}

// candidates modele gösterilecek ve yanıtı doğrulanacak kaynaklardır.
func candidates(a analysis) []hit {
	commands := catalog.search(a, 0.4, 3)
	// Olumsuz veya önleme sorusuna yaklaşık eşleşmeyle değiştirici komut önerilmez.
	inverted := preventive.MatchString(a.text)
	for _, w := range a.words {
		inverted = inverted || negation[w.fold] || negatedVerb.MatchString(w.fold)
	}
	if inverted {
		commands = slices.DeleteFunc(commands, func(h hit) bool { return !h.topic.command.ReadOnly })
	}
	notes := guides.search(a, 0.2, 5)
	if shellQuestion(a) {
		if len(notes) > 2 {
			notes = notes[:2]
		}
		return append(commands, notes...)
	}
	return append(notes, commands...)
}

func (h hit) sourceLine() string {
	if c := h.topic.command; c != nil {
		return h.topic.id + ": Windows komutu. " + strings.ReplaceAll(c.TR, "|", ", ") + ". " + c.Note
	}
	return h.topic.id + ": " + h.topic.guide.tr
}

// Kabuğu istemden tahmin ettirmek yerine çıktı şemasında sabitle.
func replyFormat(r Request) map[string]any {
	text := map[string]any{"type": "string", "minLength": 1}
	fields := map[string]any{"text": text}
	required := []string{"text"}
	if r.Mode == "help" {
		if sources := candidates(analyze(r.Message)); len(sources) > 0 {
			ids := []string{"none"}
			for _, h := range sources {
				ids = append(ids, h.topic.id)
			}
			fields["source"] = map[string]any{"type": "string", "enum": ids}
			required = append(required, "source")
		}
	}
	if r.Mode == "draft" {
		required = append(required, "draft")
		fields["draft"] = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"shell", "code"}, "properties": map[string]any{"shell": map[string]any{"type": "string", "enum": []string{r.Shell}}, "code": text}}
	}
	return map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": fields}
}
