// berops-server, BerOps merkezi sunucusudur.
//
//	berops-server serve        -config berops-server.yaml
//	berops-server migrate      -config berops-server.yaml
//	berops-server admin create -config berops-server.yaml -username admin [-role admin] [-recovery]
//	berops-server regkey create -config berops-server.yaml -name "Pilot" [-approval] [-max-uses 10] [-expires-hours 72]
//	berops-server cve sync     -config berops-server.yaml [-feeds kev,epss,msrc,nvd]
//	berops-server relay create -config berops-server.yaml -name İzmir -hostnames relay-izmir.corp.example -out ./relay-izmir
//	berops-server version
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // raporlarda kullanıcının saat dilimi (Windows sunucularda tz veritabanı yoktur)

	"golang.org/x/term"
	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/BerkayAtag/BerOps/server/internal/api"
	"github.com/BerkayAtag/BerOps/server/internal/auth"
	"github.com/BerkayAtag/BerOps/server/internal/config"
	"github.com/BerkayAtag/BerOps/server/internal/cve"
	"github.com/BerkayAtag/BerOps/server/internal/pki"
	"github.com/BerkayAtag/BerOps/server/internal/secret"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/server/internal/vuln"
	"github.com/BerkayAtag/BerOps/shared/service"
	"github.com/BerkayAtag/BerOps/shared/version"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Kullanım: berops-server <komut> [seçenekler]

Komutlar:
  serve          Sunucuyu başlatır (varsayılan)
  setup          İlk kurulum: yapılandırma dosyası, migration'lar, ilk yönetici (kurulum paketleri kullanır)
  migrate        Veritabanı migration'larını uygular
  admin create   Yerel kullanıcı oluşturur (parola BER_ADMIN_PASSWORD'dan veya terminalden okunur)
  regkey create  Ajan kayıt anahtarı oluşturur
  relay create   Şube relay'i için sertifika üretir (relay.crt, relay.key, ca.crt)
  cve sync       CVE kaynaklarını (KEV, EPSS, MSRC, NVD) hemen eşitler ve bulguları yeniden hesaplar
  version        Sürümü yazdırır

Her komut için ayrıntı: berops-server <komut> -h
`)
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		return cmdServe(args)
	case "setup":
		return cmdSetup(args)
	case "migrate":
		return cmdMigrate(args)
	case "admin":
		if len(args) == 0 || args[0] != "create" {
			return errors.New("kullanım: berops-server admin create -username <ad>")
		}
		return cmdAdminCreate(args[1:])
	case "regkey":
		if len(args) == 0 || args[0] != "create" {
			return errors.New("kullanım: berops-server regkey create -name <ad>")
		}
		return cmdRegKeyCreate(args[1:])
	case "relay":
		if len(args) == 0 || args[0] != "create" {
			return errors.New("kullanım: berops-server relay create -name <ad> -hostnames <ad1,ad2> -out <klasör>")
		}
		return cmdRelayCreate(args[1:])
	case "cve":
		if len(args) == 0 || args[0] != "sync" {
			return errors.New("kullanım: berops-server cve sync [-feeds kev,epss,msrc,nvd]")
		}
		return cmdCVESync(args[1:])
	case "version":
		fmt.Printf("berops-server %s (%s)\n", version.Version, version.Commit)
		return nil
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("bilinmeyen komut: %s", cmd)
	}
}

func newLogger(level string) *slog.Logger { return newLoggerTo(os.Stdout, level) }

func newLoggerTo(w io.Writer, level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: l}))
}

func loadConfig(fs *flag.FlagSet, args []string) (config.Config, error) {
	path := fs.String("config", "berops-server.yaml", "yapılandırma dosyası")
	if err := fs.Parse(args); err != nil {
		return config.Config{}, err
	}
	return config.Load(*path)
}

func openStore(ctx context.Context, cfg config.Config) (*store.Store, error) {
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if _, err := st.Migrate(ctx); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}

func cmdServe(args []string) error {
	cfg, err := loadConfig(flag.NewFlagSet("serve", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	if service.IsService() {
		// Windows servisi olarak standart çıktı kaybolur; günlük veri dizinine yazılır.
		lj := &lumberjack.Logger{Filename: filepath.Join(cfg.DataDir, "logs", "berops-server.log"), MaxSize: 20, MaxBackups: 5}
		defer lj.Close()
		log := newLoggerTo(lj, cfg.LogLevel)
		return service.Run(service.ServerName, func(ctx context.Context) error {
			err := serve(ctx, cfg, log)
			if err != nil {
				log.Error("sunucu durdu", "hata", err)
			}
			return err
		})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, cfg, newLogger(cfg.LogLevel))
}

// serve, sunucuyu bağlam iptal edilene kadar çalıştırır.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	// Windows servisi bu noktada SCM'ye "çalışıyor" bildirmiştir; beklemek başlatma zaman
	// aşımına yol açmaz. Durdurma isteği ctx üzerinden beklemeyi hemen keser.
	st, err := waitForStore(ctx, log, defaultDBRetry, openAndMigrate(cfg.DatabaseURL, log))
	if err != nil {
		if ctx.Err() != nil {
			log.Info("veritabanı beklenirken kapatıldı")
			return nil
		}
		return err
	}
	defer st.Close()

	ca, err := pki.LoadOrCreateCA(cfg.PKIDir(), "BerOps Root CA")
	if err != nil {
		return err
	}
	log.Info("iç CA hazır", "parmak_izi", ca.Fingerprint())

	srv, err := api.New(cfg, st, ca, log)
	if err != nil {
		return err
	}
	signKey, err := pki.LoadOrCreateSigningKey(cfg.PKIDir())
	if err != nil {
		return fmt.Errorf("aksiyon imza anahtarı hazırlanamadı: %w", err)
	}
	srv.SetSigningKey(signKey)
	box, err := secret.LoadOrCreate(cfg.PKIDir())
	if err != nil {
		return fmt.Errorf("gizli değer anahtarı hazırlanamadı: %w", err)
	}
	srv.SetSecretBox(box)

	agentCerts, err := ca.NewServerCertSource(cfg.Agent.Hostnames, serverCertValidity)
	if err != nil {
		return err
	}
	consoleTLS, err := consoleTLSConfig(cfg, ca)
	if err != nil {
		return err
	}

	servers := []*http.Server{
		{
			Addr:              cfg.Console.Listen,
			Handler:           srv.ConsoleHandler(),
			TLSConfig:         consoleTLS,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      120 * time.Second,
			IdleTimeout:       120 * time.Second,
		},
		{
			Addr:              cfg.Agent.Listen,
			Handler:           srv.AgentHandler(),
			TLSConfig:         srv.AgentTLSConfig(agentCerts.GetCertificate),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      120 * time.Second,
			IdleTimeout:       5 * time.Minute,
		},
	}

	go srv.RunMaintenance(ctx, 10*time.Minute)
	srv.RunBackground(ctx)

	errc := make(chan error, len(servers))
	for _, hs := range servers {
		go func(hs *http.Server) {
			log.Info("dinleniyor", "adres", hs.Addr)
			if err := hs.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- fmt.Errorf("%s: %w", hs.Addr, err)
			}
		}(hs)
	}

	select {
	case <-ctx.Done():
		log.Info("kapatılıyor")
	case err := <-errc:
		stop()
		return err
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, hs := range servers {
		_ = hs.Shutdown(shutdownCtx)
	}
	return nil
}

// serverCertValidity, iç CA'dan üretilen sunucu sertifikalarının ömrüdür; sertifikalar
// süre dolmadan çalışma sırasında yenilenir.
const serverCertValidity = 90 * 24 * time.Hour

// consoleTLSConfig, konsol dinleyicisinin TLS yapılandırmasıdır. Yapılandırılmış sertifika
// yüklenir; yoksa iç CA'dan üretilir ve kendiliğinden yenilenir. İç CA'dan üretilen
// sertifikaya tarayıcıların güvenmesi için CA'nın (data/pki/ca.crt) yönetici bilgisayarlarına
// dağıtılması gerekir.
func consoleTLSConfig(cfg config.Config, ca *pki.CA) (*tls.Config, error) {
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.Console.TLSCertFile != "" {
		c, err := tls.LoadX509KeyPair(cfg.Console.TLSCertFile, cfg.Console.TLSKeyFile)
		if err != nil {
			return nil, fmt.Errorf("konsol sertifikası yüklenemedi: %w", err)
		}
		tc.Certificates = []tls.Certificate{c}
		return tc, nil
	}
	src, err := ca.NewServerCertSource(cfg.Console.Hostnames, serverCertValidity)
	if err != nil {
		return nil, err
	}
	tc.GetCertificate = src.GetCertificate
	return tc, nil
}

func cmdMigrate(args []string) error {
	cfg, err := loadConfig(flag.NewFlagSet("migrate", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()
	applied, err := st.Migrate(ctx)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		fmt.Println("Veritabanı güncel.")
	}
	for _, m := range applied {
		fmt.Println("Uygulandı:", m)
	}
	return nil
}

func readPassword() (string, error) {
	if p := os.Getenv("BER_ADMIN_PASSWORD"); p != "" {
		return p, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("parola okunamadı (BER_ADMIN_PASSWORD veya standart girdi)")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, "Parola: ")
	p1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Parola (tekrar): ")
	p2, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("parolalar eşleşmiyor")
	}
	return string(p1), nil
}

// setupConfigTemplate, kurulumda yazılan yapılandırma dosyasıdır. Değerler YAML için
// tırnaklanarak yerleştirilir.
const setupConfigTemplate = `# BerOps sunucu yapılandırması (berops-server setup tarafından oluşturuldu).
# Tüm seçenekler: docs/kurulum-sunucu.md
data_dir: %s
database_url: %s
log_level: info
console:
  listen: %s
  hostnames: %s
  tls_cert_file: %s
  tls_key_file: %s
  static_dir: %s
agent:
  listen: %s
  hostnames: %s
`

// cmdSetup, ilk kurulumu yapar: yapılandırma dosyası yoksa yazar, veritabanını hazırlar ve
// hiç kullanıcı yoksa ilk yöneticiyi (kurtarma hesabı) oluşturur. Tekrar çalıştırılabilir:
// mevcut yapılandırma ve kullanıcılar korunur (yükseltme).
func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	path := fs.String("config", "berops-server.yaml", "yazılacak yapılandırma dosyası")
	dataDir := fs.String("data-dir", "data", "veri dizini (CA, paketler, günlükler)")
	dbURL := fs.String("database-url", "", "PostgreSQL bağlantı adresi (postgres://kullanıcı:parola@sunucu:5432/ber)")
	consolePort := fs.Int("console-port", 8443, "konsol HTTPS portu")
	agentPort := fs.Int("agent-port", 52311, "ajan portu")
	hostnames := fs.String("hostnames", "", "sunucunun DNS adları/IP'leri, virgülle (ajanların bağlanacağı ad ilk sırada)")
	tlsCert := fs.String("tls-cert", "", "konsol sertifikası (PEM); boşsa iç CA'dan üretilir")
	tlsKey := fs.String("tls-key", "", "konsol sertifikasının özel anahtarı (PEM)")
	staticDir := fs.String("static-dir", "", "konsol dosyalarının klasörü")
	adminUser := fs.String("admin-username", "", "ilk yönetici kullanıcı adı (parola BER_ADMIN_PASSWORD veya -admin-password)")
	adminPassword := fs.String("admin-password", "", "ilk yönetici parolası (yalnızca kurulum paketleri için; tercihen BER_ADMIN_PASSWORD)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := os.Stat(*path); errors.Is(err, os.ErrNotExist) {
		if strings.TrimSpace(*dbURL) == "" {
			return errors.New("-database-url gerekli")
		}
		if (*tlsCert == "") != (*tlsKey == "") {
			return errors.New("-tls-cert ve -tls-key birlikte verilmeli")
		}
		hosts := []string{}
		for _, h := range strings.Split(*hostnames, ",") {
			if h = strings.TrimSpace(h); h != "" {
				hosts = append(hosts, h)
			}
		}
		if len(hosts) == 0 {
			if h, err := os.Hostname(); err == nil {
				hosts = append(hosts, h)
			}
			hosts = append(hosts, "localhost")
		}
		q := func(v string) string { b, _ := json.Marshal(v); return string(b) }
		hostList, _ := json.Marshal(hosts)
		content := fmt.Sprintf(setupConfigTemplate, q(*dataDir), q(strings.TrimSpace(*dbURL)),
			q(fmt.Sprintf(":%d", *consolePort)), hostList, q(*tlsCert), q(*tlsKey), q(*staticDir),
			q(fmt.Sprintf(":%d", *agentPort)), hostList)
		if err := os.MkdirAll(filepath.Dir(*path), 0o755); err != nil {
			return err
		}
		// Yapılandırma veritabanı parolasını içerir: yalnızca sahibi okuyabilir.
		if err := os.WriteFile(*path, []byte(content), 0o600); err != nil {
			return err
		}
		fmt.Println("Yapılandırma yazıldı:", *path)
	} else if err == nil {
		fmt.Println("Mevcut yapılandırma korunuyor:", *path)
	} else {
		return err
	}

	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return fmt.Errorf("veritabanına bağlanılamadı: %w", err)
	}
	defer st.Close()
	ca, err := pki.LoadOrCreateCA(cfg.PKIDir(), "BerOps Root CA")
	if err != nil {
		return err
	}
	fmt.Println("CA parmak izi (ajan kurulumunda gerekir):", ca.Fingerprint())

	if strings.TrimSpace(*adminUser) == "" {
		return nil
	}
	n, err := st.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		fmt.Println("Kullanıcılar zaten var; ilk yönetici oluşturulmadı.")
		return nil
	}
	password := *adminPassword
	if password == "" {
		password = os.Getenv("BER_ADMIN_PASSWORD")
	}
	if err := auth.ValidatePasswordPolicy(password); err != nil {
		return fmt.Errorf("ilk yönetici parolası: %w", err)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u, err := st.CreateLocalUser(ctx, strings.TrimSpace(*adminUser), "", hash, string(auth.RoleAdmin), true)
	if err != nil {
		return err
	}
	_ = st.AppendAudit(ctx, store.AuditEntry{
		ActorType: store.ActorSystem, ActorName: "berops-server setup", Action: "user.create",
		TargetType: "user", TargetID: u.ID, Result: store.ResultSuccess,
		Params: map[string]any{"username": u.Username, "role": u.Role, "recovery": true},
	})
	fmt.Printf("İlk yönetici oluşturuldu: %s (kurtarma hesabı)\n", u.Username)
	return nil
}

func cmdAdminCreate(args []string) error {
	fs := flag.NewFlagSet("admin create", flag.ExitOnError)
	username := fs.String("username", "", "kullanıcı adı (zorunlu)")
	displayName := fs.String("display-name", "", "görünen ad")
	role := fs.String("role", string(auth.RoleAdmin), "rol: admin, technician, readonly")
	recovery := fs.Bool("recovery", false, "kurtarma admin hesabı olarak işaretle")
	cfg, err := loadConfig(fs, args)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*username) == "" {
		return errors.New("-username gerekli")
	}
	if !auth.ValidRole(auth.Role(*role)) {
		return fmt.Errorf("geçersiz rol: %s", *role)
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	if err := auth.ValidatePasswordPolicy(password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := st.CreateLocalUser(ctx, strings.TrimSpace(*username), *displayName, hash, *role, *recovery)
	if errors.Is(err, store.ErrConflict) {
		return fmt.Errorf("%q kullanıcısı zaten var", *username)
	}
	if err != nil {
		return err
	}
	_ = st.AppendAudit(ctx, store.AuditEntry{
		ActorType: store.ActorSystem, ActorName: "berops-server cli", Action: "user.create",
		TargetType: "user", TargetID: u.ID, Result: store.ResultSuccess,
		Params: map[string]any{"username": u.Username, "role": u.Role, "recovery": u.IsRecovery},
	})
	fmt.Printf("Kullanıcı oluşturuldu: %s (%s)\n", u.Username, u.Role)
	return nil
}

func cmdRegKeyCreate(args []string) error {
	fs := flag.NewFlagSet("regkey create", flag.ExitOnError)
	name := fs.String("name", "", "anahtar adı (zorunlu)")
	approval := fs.Bool("approval", false, "kayıt yönetici onayı gerektirsin")
	maxUses := fs.Int("max-uses", 0, "en fazla kullanım sayısı (0 = sınırsız)")
	expiresHours := fs.Int("expires-hours", 0, "geçerlilik süresi, saat (0 = süresiz)")
	cfg, err := loadConfig(fs, args)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return errors.New("-name gerekli")
	}
	secret, prefix, err := auth.NewRegistrationKey()
	if err != nil {
		return err
	}
	n := store.NewRegistrationKey{
		Name: *name, KeyHash: auth.HashToken(secret), KeyPrefix: prefix, RequireApproval: *approval,
	}
	if *maxUses > 0 {
		n.MaxUses = maxUses
	}
	if *expiresHours > 0 {
		t := time.Now().Add(time.Duration(*expiresHours) * time.Hour)
		n.ExpiresAt = &t
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	ca, err := pki.LoadOrCreateCA(cfg.PKIDir(), "BerOps Root CA")
	if err != nil {
		return err
	}
	k, err := st.CreateRegistrationKey(ctx, n)
	if err != nil {
		return err
	}
	_ = st.AppendAudit(ctx, store.AuditEntry{
		ActorType: store.ActorSystem, ActorName: "berops-server cli", Action: "regkey.create",
		TargetType: "registration_key", TargetID: k.ID, Result: store.ResultSuccess,
		Params: map[string]any{"name": k.Name, "require_approval": k.RequireApproval},
	})
	fmt.Printf("Kayıt anahtarı oluşturuldu: %s\n\n", k.Name)
	fmt.Printf("  Anahtar       : %s\n", secret)
	fmt.Printf("  CA parmak izi : %s\n\n", ca.Fingerprint())
	fmt.Println("Anahtar yalnızca şimdi gösterilir; güvenli bir yerde saklayın.")
	return nil
}

func cmdCVESync(args []string) error {
	fs := flag.NewFlagSet("cve sync", flag.ExitOnError)
	feeds := fs.String("feeds", strings.Join(cve.AllFeeds, ","), "eşitlenecek kaynaklar")
	cfg, err := loadConfig(fs, args)
	if err != nil {
		return err
	}
	var list []string
	for _, f := range strings.Split(*feeds, ",") {
		if f = strings.TrimSpace(f); f != "" {
			list = append(list, f)
		}
	}
	log := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		return err
	}
	eng, err := vuln.New(ctx, st, log)
	if err != nil {
		return err
	}
	syncer := &cve.Syncer{
		Store: st, Log: log, Products: eng.TrackedProducts, NVDAPIKey: cfg.CVE.NVDAPIKey,
		MSRCMonths: cfg.CVE.MSRCMonths, OfflineDir: cfg.CVE.OfflineDir,
	}
	syncErr := syncer.Sync(ctx, list...)
	eng.RecomputeAll()
	if err := eng.Flush(ctx); err != nil {
		return errors.Join(syncErr, err)
	}
	return syncErr
}

func cmdRelayCreate(args []string) error {
	fs := flag.NewFlagSet("relay create", flag.ExitOnError)
	name := fs.String("name", "", "relay adı (ör. İzmir şubesi)")
	hosts := fs.String("hostnames", "", "ajanların relay'e bağlanacağı DNS adları/IP'ler, virgülle")
	out := fs.String("out", "", "sertifika dosyalarının yazılacağı yeni klasör")
	years := fs.Int("years", 2, "sertifika geçerliliği (yıl)")
	cfg, err := loadConfig(fs, args)
	if err != nil {
		return err
	}
	var hostList []string
	for _, h := range strings.Split(*hosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hostList = append(hostList, h)
		}
	}
	if strings.TrimSpace(*name) == "" || len(hostList) == 0 || *out == "" {
		return errors.New("-name, -hostnames ve -out gerekli")
	}
	if _, err := os.Stat(*out); err == nil {
		return fmt.Errorf("%s zaten var; yeni bir klasör adı verin", *out)
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	ca, err := pki.LoadOrCreateCA(cfg.PKIDir(), "BerOps Root CA")
	if err != nil {
		return err
	}
	id, err := newRelayID()
	if err != nil {
		return err
	}
	rc, err := ca.IssueRelayCert(id, hostList, time.Duration(*years)*365*24*time.Hour)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o700); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
		mode os.FileMode
	}{{"relay.crt", rc.CertPEM, 0o644}, {"relay.key", rc.KeyPEM, 0o600}, {"ca.crt", ca.CertPEM, 0o644}} {
		if err := os.WriteFile(filepath.Join(*out, f.name), f.data, f.mode); err != nil {
			return err
		}
	}
	r, err := st.CreateRelay(ctx, id, strings.TrimSpace(*name), hostList, rc.Serial, rc.NotAfter)
	if err != nil {
		return err
	}
	_ = st.AppendAudit(ctx, store.AuditEntry{
		ActorType: store.ActorSystem, ActorName: "berops-server cli", Action: "relay.create",
		TargetType: "relay", TargetID: r.ID, Result: store.ResultSuccess,
		Params: map[string]any{"name": r.Name, "hostnames": hostList},
	})
	fmt.Printf("Relay oluşturuldu: %s (%s)\n", r.Name, r.ID)
	fmt.Printf("Dosyalar: %s (relay.key gizlidir; yalnızca relay makinesine kopyalayın)\n", *out)
	fmt.Println("Relay makinesinde: berops-relay -server <sunucu ajan adresi> -dir <klasör>")
	fmt.Println("Ajanlarda sunucu adresi olarak relay adresini verin; CA parmak izi aynı kalır.")
	return nil
}

func newRelayID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
