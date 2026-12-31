package jobs

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

type deferConflict struct{}

func (deferConflict) Error() string   { return "iptal" }
func (deferConflict) StatusCode() int { return 409 }

type deferClient struct {
	jobs      []protocol.SignedJob
	reports   []string
	cancelled bool
	// onStatus doluysa bildirimden önce çağrılır; hata bağlantı kopmasını taklit eder.
	onStatus func(status string) error
	// server true ise sunucu gibi çalışan veya sonuçlanan işi yeniden vermez.
	server bool
}

func (c *deferClient) Jobs(context.Context) ([]protocol.SignedJob, error) {
	if n := len(c.reports); c.server && n > 0 && c.reports[n-1] != "kur:downloading" {
		return nil, nil
	}
	return c.jobs, nil
}

func (c *deferClient) JobStatus(_ context.Context, id string, s protocol.JobStatusRequest) error {
	if c.cancelled {
		return deferConflict{}
	}
	if c.onStatus != nil {
		if err := c.onStatus(s.Status); err != nil {
			return err
		}
	}
	c.reports = append(c.reports, id+":"+s.Status)
	return nil
}

func (c *deferClient) DownloadPackage(_ context.Context, _, _, dest string) error {
	return os.WriteFile(dest, []byte("paket"), 0o600)
}

type deferEnv struct {
	t      *testing.T
	dir    string
	key    ed25519.PrivateKey
	client *deferClient
	r      *Runner
	now    time.Time
	shown  []protocol.Prompt
	show   func(context.Context, protocol.Prompt) (int, error)
	runs   int
}

func newDeferEnv(t *testing.T, deferrals, minutes int, validity time.Duration) *deferEnv {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	e := &deferEnv{t: t, dir: t.TempDir(), key: key, client: &deferClient{}, now: time.Now()}
	sum := sha256.Sum256([]byte("paket"))
	e.add(protocol.Job{
		ID: "kur", Kind: protocol.JobInteractive, Command: "kur", ExpiresAt: e.now.Add(validity),
		Package: &protocol.JobPackage{ID: "p", FileName: "p.msi", Size: 5, SHA256: hex.EncodeToString(sum[:])},
		Prompt: &protocol.Prompt{Operation: protocol.JobDeployPackage, Message: "x", Seconds: 10,
			Deferrals: deferrals, DeferMinutes: minutes},
	})
	e.restart()
	return e
}

func (e *deferEnv) add(j protocol.Job) {
	j.MachineID, j.TimeoutSeconds = "m1", 30
	sj, err := protocol.SignJob(e.key, j)
	if err != nil {
		e.t.Fatal(err)
	}
	e.client.jobs = append(e.client.jobs, sj)
}

// restart, ajanın yeniden başlamasını taklit eder: yalnızca diskteki günlük kalır.
func (e *deferEnv) restart() {
	pub := e.key.Public().(ed25519.PublicKey)
	e.r = New(e.dir, e.client, slog.New(slog.NewTextHandler(io.Discard, nil)), "m1", func() ed25519.PublicKey { return pub })
	e.r.now = func() time.Time { return e.now }
	e.r.Exec = func(context.Context, Spec) Result { e.runs++; return Result{} }
	e.r.show = func(ctx context.Context, p protocol.Prompt) (int, error) {
		e.shown = append(e.shown, p)
		return e.show(ctx, p)
	}
}

func deferAnswer(code int, err error) func(context.Context, protocol.Prompt) (int, error) {
	return func(context.Context, protocol.Prompt) (int, error) { return code, err }
}

func (e *deferEnv) process(shown, runs int) {
	e.t.Helper()
	e.r.Process(context.Background())
	if len(e.shown) != shown || e.runs != runs {
		e.t.Fatalf("pencere=%d çalışan=%d, beklenen %d/%d (%v)", len(e.shown), e.runs, shown, runs, e.client.reports)
	}
}

// Erteleme diğer işleri bekletmez, ajan yeniden başlayınca hak yenilenmez, haklar bitince kurulur.
func TestInstallDeferral(t *testing.T) {
	e := newDeferEnv(t, 2, 15, 8*time.Hour)
	e.add(protocol.Job{ID: "diger", Kind: protocol.JobRunCommand, Command: "x", ExpiresAt: e.now.Add(time.Hour)})
	e.show = deferAnswer(11, nil)
	e.process(1, 1) // yalnızca "diger" çalıştı
	if slices.Contains(e.client.reports, "kur:running") || !slices.Contains(e.client.reports, "diger:succeeded") {
		t.Fatal(e.client.reports)
	}
	e.now = e.now.Add(14 * time.Minute)
	e.process(1, 1)
	e.restart()
	e.process(1, 1)
	e.now = e.now.Add(time.Minute)
	e.process(2, 1)
	e.now = e.now.Add(15 * time.Minute)
	e.show = deferAnswer(10, nil)
	e.process(3, 2)
	for i, want := range []int{2, 1, 0} {
		if e.shown[i].Deferrals != want || !e.shown[i].Valid() {
			t.Errorf("%d. pencere: %+v", i+1, e.shown[i])
		}
	}
	running, done := slices.Index(e.client.reports, "kur:running"), slices.Index(e.client.reports, "kur:succeeded")
	if running < 0 || done < running {
		t.Error(e.client.reports)
	}
	e.process(3, 2) // tekrar teslimde yeniden kurulmaz
}

// Geri sayımda kapanan ajan işi başarısız saymaz; açılışta oturum yoksa da kurulum sürer.
func TestInstallSurvivesShutdown(t *testing.T) {
	e := newDeferEnv(t, 1, 15, 8*time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.show = func(context.Context, protocol.Prompt) (int, error) { cancel(); return 0, nil }
	e.r.Process(ctx)
	if e.runs != 0 || slices.Contains(e.client.reports, "kur:failed") {
		t.Fatal("kapanış işi sonuçlandırmamalı", e.client.reports)
	}
	e.restart()
	e.show = deferAnswer(0, errors.New("oturum yok"))
	start := time.Now()
	e.process(2, 1)
	if time.Since(start) < 9*time.Second {
		t.Error("geri sayım beklenmeden kuruldu")
	}
}

// Kalan süreye sığmayan haklar düşer; iptal edilen iş ertelemeden sonra kurulmaz.
func TestInstallDeferralBounds(t *testing.T) {
	e := newDeferEnv(t, 5, 30, 70*time.Minute)
	e.show = deferAnswer(11, nil)
	e.process(1, 0)
	if e.shown[0].Deferrals != 2 {
		t.Fatalf("70 dakikaya 2 erteleme sığar: %+v", e.shown[0])
	}
	e.now = e.now.Add(30 * time.Minute)
	e.client.cancelled = true
	e.process(1, 0)

	e = newDeferEnv(t, 1, 15, time.Hour)
	e.show = deferAnswer(0, errors.New("oturum yok"))
	e.process(1, 0)
	if !slices.Contains(e.client.reports, "kur:failed") {
		t.Error("ilk bildirim gösterilemezse iş başarısız bildirilmeli")
	}
}

// "Çalışıyor" bildirildikten sonra aniden kapanan ajan işi başarısız bildirir; yeniden kurmaz.
func TestInstallCrashAfterRunning(t *testing.T) {
	e := newDeferEnv(t, 1, 15, 8*time.Hour)
	e.client.server = true
	e.show = deferAnswer(10, nil)
	e.client.onStatus = func(status string) error {
		if status == protocol.TargetRunning {
			e.client.reports = append(e.client.reports, "kur:running")
			panic("ani kapanma")
		}
		return nil
	}
	func() {
		defer func() { _ = recover() }()
		e.r.Process(context.Background())
	}()
	// Açılışta sunucuya ulaşılamazsa sonuç kaybolmaz ve yineleme zamanlanır.
	e.client.onStatus = func(string) error { return errors.New("bağlantı yok") }
	e.restart()
	e.process(1, 0)
	if !e.r.retrying {
		t.Error("bildirim yinelenmeli")
	}
	e.client.onStatus = nil
	e.process(1, 0)
	if want := []string{"kur:downloading", "kur:downloading", "kur:running", "kur:failed"}; !slices.Equal(e.client.reports, want) {
		t.Fatal(e.client.reports)
	}
	e.client.server = false // yinelenen teslim de kurulumu başlatmaz
	e.process(1, 0)
}

// Hizmet "çalışıyor" bildirimi sırasında durdurulursa kurulum başlamamıştır; açılışta bir kez kurulur.
func TestInstallStopAfterRunning(t *testing.T) {
	for name, answer := range map[string]error{"ulaştı": nil, "yanıt kayboldu": errors.New("bağlantı koptu")} {
		t.Run(name, func(t *testing.T) {
			e := newDeferEnv(t, 2, 15, 8*time.Hour)
			e.client.server = true
			e.show = deferAnswer(10, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e.client.onStatus = func(status string) error {
				if status != protocol.TargetRunning {
					return nil
				}
				cancel()
				if answer != nil {
					e.client.reports = append(e.client.reports, "kur:running")
				}
				return answer
			}
			e.r.Process(ctx)
			if e.runs != 0 || e.client.reports[len(e.client.reports)-1] != "kur:running" {
				t.Fatal(e.runs, e.client.reports)
			}
			e.client.onStatus = func(string) error { return errors.New("bağlantı yok") }
			e.restart()
			e.process(1, 0)
			if !e.r.retrying {
				t.Error("bildirim yinelenmeli")
			}
			e.client.onStatus = nil
			e.process(2, 1)
			if e.shown[1].Deferrals != 2 || !slices.Contains(e.client.reports, "kur:succeeded") {
				t.Error(e.shown[1], e.client.reports)
			}
			e.process(2, 1)
			e.restart()
			e.process(2, 1)
		})
	}
}
