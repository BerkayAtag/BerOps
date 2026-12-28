// berops-katalog, hazır paket katalogunu üretir (katalog iş akışı kullanır).
//
//	berops-katalog -winget ./winget-pkgs -casks https://formulae.brew.sh/api/cask.json -o katalog.json.gz
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/catalog/build"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func run() error {
	winget := flag.String("winget", "", "winget-pkgs git deposunun yolu")
	casks := flag.String("casks", "", "Homebrew cask.json dosyası veya https adresi")
	out := flag.String("o", "katalog.json.gz", "çıktı dosyası")
	minWin := flag.Int("min-windows", 0, "Windows kaydı bu sayının altındaysa hata ver")
	minMac := flag.Int("min-macos", 0, "macOS kaydı bu sayının altındaysa hata ver")
	flag.Parse()
	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) }

	f := &catalog.File{Schema: catalog.Schema, Generated: time.Now().UTC().Truncate(time.Second), Sources: map[string]string{}}
	if *winget != "" {
		e, err := build.Winget(*winget, logf)
		if err != nil {
			return err
		}
		f.Entries = append(f.Entries, e...)
		if rev, err := exec.Command("git", "-C", *winget, "rev-parse", "HEAD").Output(); err == nil {
			f.Sources["winget-pkgs"] = strings.TrimSpace(string(rev))
		}
	}
	if *casks != "" {
		data, err := read(*casks)
		if err != nil {
			return err
		}
		e, err := build.Casks(data, logf)
		if err != nil {
			return err
		}
		f.Entries = append(f.Entries, e...)
		f.Sources["homebrew-cask"] = *casks
	}
	build.Finish(f.Entries)
	slices.SortFunc(f.Entries, func(a, b *catalog.Entry) int { return strings.Compare(a.ID, b.ID) })
	count := map[string]int{}
	for _, e := range f.Entries {
		count[e.Platform]++
	}
	if count[protocol.PlatformWindows] < *minWin || count[protocol.PlatformDarwin] < *minMac {
		return fmt.Errorf("beklenenden az kayıt üretildi: %v", count)
	}
	var buf bytes.Buffer
	if err := catalog.Write(&buf, f); err != nil {
		return err
	}
	// Üretilen dosya, sunucunun kullandığı okuyucuyla doğrulanır.
	check, err := catalog.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		return err
	}
	logf("katalog: %d Windows, %d macOS kaydı, %d KB", count[protocol.PlatformWindows], count[protocol.PlatformDarwin], buf.Len()>>10)
	if len(check.Entries) != len(f.Entries) {
		return fmt.Errorf("doğrulamada %d kayıt düştü", len(f.Entries)-len(check.Entries))
	}
	return os.WriteFile(*out, buf.Bytes(), 0o644)
}

func read(src string) ([]byte, error) {
	if !strings.HasPrefix(src, "https://") {
		return os.ReadFile(src)
	}
	c := &http.Client{Timeout: 5 * time.Minute}
	resp, err := c.Get(src)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", src, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}
