package assistant

import (
	"regexp"
	"sort"
	"strings"
)

// Arama sözlüğü: "kök" veya "biçim>kök". Kökler katlanmış (Türkçe karaktersiz, küçük) yazılır.
// Aynı kavramın eş anlamlıları ve İngilizcesi tek köke indirilir; en uzun kök kazanır.
const lexiconText = `
bilgisayar laptop>bilgisayar dizustu>bilgisayar kapali kapaliyken>kapali kapaliysa>kapali makine>bilgisayar pc>bilgisayar computer>bilgisayar machine>bilgisayar sistem system>sistem windows powershell cmd
ad name>ad hostname tarih date>tarih saat time>saat clock>saat zaman dilim zone>dilim
islem surec>islem process>islem gorev task>gorev islemci cpu>islemci processor>islemci program uygulama>program yazilim>program application>program app>program software>program
calis running>calis started>calis calismayan calismiyor>calismayan calistir run>calistir kullan kullanil>kullan using>kullan use>kullan kullanim usage>kullanim kullanici user>kullanici
ram bellek>ram belleg>ram memory>ram tuket yor doldur hizmet servis>hizmet service>hizmet otomatik automatic>otomatik
dur stopped>dur durum durdur stop>durdur status>durum baslat start>baslat basla baslangic startup>baslangic yeniden tekrar>yeniden
tur type>tur yapilandirma configuration>yapilandirma bagimlilik bagimlilig>bagimlilik dependenc>bagimlilik dependent bagli connected>bagli
surucu drive>surucu driver>surucu disk disc>disk ssd alan space>alan bos free>bos doluluk dolu>doluluk yer boyut size>boyut saglik saglig>saglik health>saglik fiziksel physical>fiziksel
bolum partition>bolum surum version>surum yapi build>yapi numara number>numara bilgi information>bilgi info>bilgi ozet donanim hardware>donanim sure uptime gun
acik son last>son recent>son acil acilis cok most>cok top>cok ip ipv4 adres address>adres ag network>ag ayar ayarlari>ayar ayarlarini>ayar ayarlarinin>ayar ayarlarina>ayar ayarlarinda>ayar setting>ayar ayarla
mac bagdastirici adapter>bagdastirici kart card>kart hiz speed>hiz varsayilan default>varsayilan gecit gecid>gecit gateway dns
onbellek onbelleg>onbellek cache>onbellek sunucu server>sunucu host>sunucu yonlendirme rota route>rota tablo table>tablo arp komsu
baglanti connection>baglanti tcp yuklu kurulu>yuklu installed>yuklu yuklenmemis yuklenen>yuklu kurulan>yuklu kaydet save>kaydet bugun today>bugun degisen changed>degisen modified>degisen hafta calismadig>calismayan calismiyorsa>calismayan calisip>calis uyar uyari>uyar warn>uyar warning>uyar aktif active>aktif port dinle dinlen>dinle dinleme>dinle dinlenmedig>dinlenmedi listening>dinle
ping test erisim erisil>erisim uzak uzaktan>uzak remote>uzak cozumleme resolve>cozumleme resolution>cozumleme lookup kayit kayd>kayit sorgu query>sorgu izleme yol tracert traceroute
internet profil profile>profil kablosuz wifi>kablosuz wireless>kablosuz sinyal signal>sinyal guc power>guc kayitli saved>kayitli
guvenlik security>guvenlik duvar kural rule>kural gelen inbound>gelen izin permission>izin ekle add>ekle proxy vekil duzeltme hotfix>duzeltme yama patch>yama
guncelle guncelleme update>guncelleme guncel eksik missing>eksik bekleyen bekliyor>bekleyen pending>bekleyen gecmis history>gecmis kb
gerekiyor required>gerekiyor gerekir>gerekiyor magaza store>magaza appx paket package>paket zamanlanmis scheduled>zamanlanmis zamanlayici ayrinti detail>ayrinti sonuc result>sonuc
aygit cihaz>aygit device>aygit sorunlu problem>sorunlu hata error>hata hatali usb takili bios seri serial>seri model marka cekirdek core>cekirdek miktar toplam total>toplam
ekran kart gpu graphics pil batarya>pil battery>pil yuzde level plan scheme>plan etkin yerel local>yerel hesap hesab>hesap account>hesap yonetici administrator>yonetici admin>yonetici
grup group>grup uye member>uye oturum session>oturum acmis>ac acan>ac ac kim parola sifre>parola password>parola politika policy>politika ilke>politika policies>politika kilitleme lockout>kilitleme
gecerli current>gecerli etki denetleyici controller>denetleyici uygulanan applied>uygulanan gpresult gpupdate olay event>olay gunluk gunlug>gunluk log>gunluk
basarisiz failed>basarisiz deneme attempt>deneme giris login>giris logon>giris kapanma shutdown>kapanma neden why>neden beklenmeyen beklenmedik>beklenmeyen unexpected>beklenmeyen
mavi blue dokum dump>dokum minidump coken crash defender antivirus virus koruma tehdit threat>tehdit algilanan detected>algilanan bulunan bitlocker sifreleme encryption>sifreleme sifreli
tpm guvenli secure onyukleme boot paylasim paylasil>paylasim share>paylasim shared>paylasim klasor dizin>klasor folder>klasor directory>klasor directories>klasor smb eslenmis mapped>eslenmis
yazici printer>yazici yazdirma print>yazdirma spooler kuyruk kuyrug>kuyruk queue>kuyruk isler>isjob job>isjob dosya file>dosya icerik icerig>icerik buyuk large>buyuk largest>buyuk biggest>buyuk
kapla ara find>ara search>ara bul metin text>metin string kelime satir line>satir hash sha256 checksum imza signature>imza imzali digital dijital ntfs defter deger value>deger anahtar key>anahtar oku read>oku yaz
ortam cevre degisken variable>degisken environment sertifika certificate>sertifika dolacak dolan biten expiring expired esitle esitleme sync ntp framework dotnet net yurutme execution betik script>betik
etkinlestirme activation>etkinlestirme etkinlestir enable>etkinlestir enabled lisans license>lisans lisansli ozellik ozellig>ozellik feature>ozellik goruntu image>goruntu bozuk bozulma bilesen component>bilesen depo
denetim denetle check>denetle dogrula verify>dogrula golge shadow>golge kopya cop>kopya copies>kopya masaustu desktop>masaustu rdp hosts sanal virtual>sanal pagefile berops ajan agent>ajan
kapat close>kapat sil delete>sil kaldir uninstall>kaldir remove>kaldir temizle clear>temizle clean>temizle cleanup>temizle bosalt empty>bosalt flush sonlandir kill>sonlandir oldur>sonlandir end>sonlandir
yenile renew>yenile iptal cancel>iptal abort>iptal olustur create>olustur kopyala copy>kopyala yedekle adlandir rename>adlandir degistir change>degistir sikistir compress>sikistir zip ziple extract unzip cikar arsiv
msi sessiz silent>sessiz tara tarama scan>tarama sifirla reset>sifirla onar repair>onar kucult resync senkronize ayarla ata assign>ata set engelle block>engelle devre disi gonder send>gonder resubmit mesaj ileti message>mesaj
kur install>kur yukle upload>yukle hizli quick>hizli geri donusum recycle cop temp gecici temporary>gecici softwaredistribution winsxs dism sfc scannow restorehealth robocopy chkdsk gpu
bildirim notification>bildirim notice>bildirim bilgilendirme erteleme ertele defer>ertele sayim countdown zorla force>zorla toplu bundle>toplu adim step>adim sira sirala order>sira sablon template>sablon aktar export>aktar import
iyilestirme iyilestir>iyilestirme remediation>iyilestirme kademeli rollout>kademeli staged>kademeli pilot halka asama stage>asama duraklat pause>duraklat bakim maintenance>bakim pencere window>pencere onay approval>onay approve>onay onayla>onay goz
zamanla schedule>zamanla ileri gecerlilik expiry>gecerlilik suresi hedef target>hedef filo fleet>filo sec select>sec etiket tag>etiket kutuphane library>kutuphane katalog catalog>katalog hazir ready>hazir rapor report>rapor
terminal rol role>rol yetki teknisyen technician>teknisyen readonly api relay kod code>kod kanal eposta mail>eposta email>eposta webhook sinir limit>sinir hizlandir bant bandwidth>bant dagit dagitim deploy>dagit deployment>dagitim
aksiyon action>aksiyon yeni new>yeni baseline taslak draft>taslak berai kucult minimize>kucult sekme tab>sekme cevrimdisi offline>cevrimdisi gorunmuyor gorunme>gorunmuyor yedek yedeg>yedek backup>yedek
baslatilamayan csv json envanter inventory>envanter kilitli kilitlen>kilitli locked>kilitli monitor modul module>modul anakart birim volume>birim entra intune wsus wmi cim winrm kerberos bilet ticket>bilet zaman asim>asimi asimi timeout>asimi
sertifika filtre filter>filtre filtrele>filtre model uretici manufacturer>uretici cevrimici online>cevrimici eslesen matching>eslesen kurtarma recovery>kurtarma
`

// Ekler zincir halinde sınanır: "hizmet"+"ler"+"in"+"i".
var suffixes = strings.Fields(`lar ler i u in un nin nun a e ya ye yi yu n m im um si su sini sunu de da te ta den dan ten tan ki nda nde ndan nden ni nu na ne la le yla yle
dir dur tir tur ma me mak mek iyor uyor yor ir ar er r ur an en yan yen dik dig dug mis mus di du ti tu s es ing ed li lu lik luk ip up arak erek ca ce ilir ulur sa se ysa yse abilir ebilir ayim eyim irim arim erim urum il ul iniz unuz`)

// İki harfli köklerde yalnız ad çekim ekleri kabul edilir ("ip" ile "ipucu" karışmasın).
var shortSuffixes = regexp.MustCompile(`^(ler|lar|leri|lari|lerin|larin|lerini|larini|i|u|in|un|ini|a|e|da|de|dan|den|daki|deki|inda|inde|indaki|indeki|ine|ina|yi)$`)

type base struct{ form, root string }

var bases, exactBase = func() ([]base, map[string]string) {
	var list []base
	exact := map[string]string{}
	for _, item := range strings.Fields(lexiconText) {
		form, root, ok := strings.Cut(item, ">")
		if !ok {
			root = form
		}
		if _, dup := exact[form]; !dup {
			exact[form] = root
			list = append(list, base{form, root})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return len(list[i].form) > len(list[j].form) })
	return list, exact
}()

var folder = strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ş", "s", "ş", "s", "Ç", "c", "ç", "c", "Ğ", "g", "ğ", "g", "Ü", "u", "ü", "u", "Ö", "o", "ö", "o",
	"Â", "a", "â", "a", "Î", "i", "î", "i", "Û", "u", "û", "u", "\u0307", "", "\u0327", "", "\u0306", "", "\u0308", "")

// fold büyük/küçük harf ve Türkçe karakter farkını kaldırır.
func fold(s string) string { return strings.ToLower(folder.Replace(s)) }

func suffixChain(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > 14 {
		return false
	}
	for _, x := range suffixes {
		if strings.HasPrefix(s, x) && suffixChain(s[len(x):]) {
			return true
		}
	}
	return false
}

// root katlanmış sözcüğü sözlükteki köküne indirir; bilinmeyen sözcük aynen döner.
func root(w string) string {
	if r, ok := exactBase[w]; ok {
		return r
	}
	for _, b := range bases {
		rest, ok := strings.CutPrefix(w, b.form)
		if !ok || len(b.form) < 2 {
			continue
		}
		if len(b.form) == 2 {
			if shortSuffixes.MatchString(rest) {
				return b.root
			}
		} else if suffixChain(rest) {
			return b.root
		}
	}
	return w
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var stopwords = set(`icin ile ve veya bir bu su o nasil ne nedir neler hangi hangisi kac kadar var yok lutfen bana istiyorum isterim salt okunur en at tum butun tumu hepsi olan olarak olup
icindeki altindaki altinda under uzerinde uzerindeki ki da de misin musun simdi anda benim kendi belirli adli isimli birak biraktir et ederim edilir eder etmek etsin yap yaparim yapilir yapmak yapabilirim yapmaliyim yapar dedim olur
goster gosterir gosterilir gostermek goruntule goruntulerim goruntulenir gorurum gorebilirim gorulur gor gormek listele listelerim listelenir listelemek liste listesi listesini sorgula sorgularim sorgulanir
yazdir getir ver verir bak bakarim bakilir kontrol kontrolu ogren ogrenirim ogrenebilirim ogrenmek komut komutu komutunu komutla komutuyla komutlari satiri
the a an of on in to for my me how do does i what which show list get display view all with are this that please can you command and by from there give it be`)

var readVerbs = regexp.MustCompile(`\b(goster|listele|sorgula|yazdir\b|getir|goruntule|show|list\b|display)`)

// Eksikliği aramayı bozmayan, sorguda fazladan bulunabilen sözcükler.
var weakWords = set(`bilgisayar windows sistem powershell cmd mevcut`)

type word struct{ orig, fold string }

var (
	apostrophe = regexp.MustCompile(`([\p{L}\p{N}])['’]\p{L}+`)
	wordRe     = regexp.MustCompile(`[\p{L}\p{N}_][\p{L}\p{N}_.+$-]*`)
	pathRe     = regexp.MustCompile("[\"'“]([A-Za-z]:\\\\[^\"'”<>|&%^!;`$*?\\n]*)[\"'”]|([A-Za-z]:\\\\[^\\s\"'’<>|&%^!;,`$()*?]*)")
)

// expansions tek sözcüğü birden çok köke açar.
func expand(f string) []string {
	switch {
	case strings.HasPrefix(f, "firewall"):
		return []string{"guvenlik", "duvar"}
	case strings.HasPrefix(f, "domain"):
		return []string{"etki", "alan"}
	case strings.HasPrefix(f, "restart"), strings.HasPrefix(f, "reboot"):
		return []string{"yeniden", "baslat"}
	case strings.HasPrefix(f, "registry"), f == "regedit":
		return []string{"kayit", "defter"}
	case strings.HasPrefix(f, "gpo"):
		return []string{"grup", "politika"}
	case f == "disable":
		return []string{"devre", "disi"}
	case f == "popup", f == "pop-up":
		return []string{"bildirim"}
	}
	return nil
}

// analysis bir metnin arama için çözümlenmiş halidir.
type analysis struct {
	words []word   // yol ve ekler ayıklanmış özgün sözcükler
	roots []string // words ile aynı sırada; durak sözcükte boş
	extra map[string]bool
	paths []string
	text  string // katlanmış sözcükler, tek boşluklu
}

func analyze(s string) analysis {
	var a analysis
	a.extra = map[string]bool{}
	s = pathRe.ReplaceAllStringFunc(s, func(m string) string {
		p := strings.TrimRight(strings.Trim(m, "\"'“”"), ".:")
		if len(p) > 3 {
			p = strings.TrimRight(p, `\`)
		}
		a.paths = append(a.paths, p)
		return " "
	})
	s = apostrophe.ReplaceAllString(s, "$1")
	s = regexp.MustCompile(`(?i)\bwi-fi`).ReplaceAllString(s, "wifi")
	s = regexp.MustCompile(`(?i)\be-(posta|mail)`).ReplaceAllString(s, "eposta")
	var folded []string
	hasCommand := false
	for i, o := range wordRe.FindAllString(s, 400) {
		o = strings.TrimRight(o, ".-+")
		f := fold(o)
		folded = append(folded, f)
		hasCommand = hasCommand || strings.HasPrefix(f, "komut") || f == "command"
		r := ""
		switch {
		case i == 0 && f == "is", regexp.MustCompile(`^m[iu](dir|dur)?$`).MatchString(f):
			r = "mi?"
		case f == "is" || stopwords[f]:
		case kbRe.MatchString(o):
			r = f
			a.extra["kb"] = true
		case hasCommand && strings.HasPrefix(f, "yaz") && root(f) == "yaz":
		default:
			if more := expand(f); more != nil {
				r = more[0]
				for _, x := range more {
					a.extra[x] = true
				}
			} else {
				r = root(f)
			}
		}
		a.words, a.roots = append(a.words, word{o, f}), append(a.roots, r)
	}
	a.text = strings.Join(folded, " ")
	return a
}

// set çözümlenen metnin içerik kökleridir.
func (a analysis) set() map[string]bool {
	m := map[string]bool{}
	for _, r := range a.roots {
		if r != "" {
			m[r] = true
		}
	}
	for r := range a.extra {
		m[r] = true
	}
	return m
}

var (
	turkishRe = regexp.MustCompile(`[ığşçöüİĞŞÇÖÜ]`)
	englishRe = regexp.MustCompile(`\b(the|how|what|which|show|list|is|are|my|to|of|do|does|can|why|when|get|disable|delete|restart|stop|start|clear|check)\b`)
	turkishW  = regexp.MustCompile(`\b(nasil|goster|listele|nedir|icin|bir|ve|mi|mu|ne|hangi|kac|ile)\b`)
)

func isEnglish(q string) bool {
	f := fold(q)
	return !turkishRe.MatchString(q) && englishRe.MatchString(f) && !turkishW.MatchString(f)
}
