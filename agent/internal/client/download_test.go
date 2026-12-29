package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWSUSResumeValidatesCatalog(t *testing.T) {
	for _, tc := range []struct {
		name, validator string
		status          int
		wantRange       bool
	}{
		{"legacy partial restarts", "", http.StatusOK, false},
		{"unchanged resumes", `"old"`, http.StatusPartialContent, true},
		{"changed replaces", `"old"`, http.StatusOK, true},
		{"invalid range recovers", `"old"`, http.StatusRequestedRangeNotSatisfiable, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "catalog.cab")
			if err := os.WriteFile(dest+".part", []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.validator != "" {
				if err := os.WriteFile(dest+".part.validator", []byte(tc.validator), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				wantRange := tc.wantRange && calls == 1
				if (r.Header.Get("Range") == "bytes=3-") != wantRange {
					t.Error("yanlış Range başlığı")
				}
				if wantRange && r.Header.Get("If-Range") != tc.validator {
					t.Error("If-Range eksik")
				}
				status := tc.status
				if calls > 1 {
					status = http.StatusOK
				}
				w.Header().Set("ETag", `"new"`)
				if status == http.StatusPartialContent {
					w.Header().Set("Content-Range", "bytes 3-5/6")
				}
				w.WriteHeader(status)
				_, _ = w.Write([]byte("new"))
			}))
			defer s.Close()
			u, _ := url.Parse(s.URL)
			c := &Client{base: u, http: s.Client()}
			err := c.DownloadWSUSCab(context.Background(), dest)
			if tc.status == http.StatusRequestedRangeNotSatisfiable {
				if err == nil {
					t.Fatal("416 hata olmalı")
				}
				err = c.DownloadWSUSCab(context.Background(), dest)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(dest)
			want := "new"
			if tc.status == http.StatusPartialContent {
				want = "oldnew"
			}
			if err != nil || string(got) != want {
				t.Fatalf("got %q, err %v; want %q", got, err, want)
			}
		})
	}
}

func TestPackageDownloadStalledConnection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	hc := server.Client()
	hc.Timeout = 150 * time.Millisecond
	c := &Client{base: u, http: hc}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := time.Now()
	err := c.DownloadPackage(ctx, "package", "action", filepath.Join(t.TempDir(), "package"))
	if err == nil {
		t.Fatal("veri akışı duran indirme hata döndürmeli")
	}
	if time.Since(started) > time.Second {
		t.Fatal("duran indirme istemcinin boşta bekleme süresi içinde bitmedi")
	}
}

func TestPackageDownloadProgressExtendsIdleTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i < 5; i++ {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(80 * time.Millisecond)
		}
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	hc := server.Client()
	hc.Timeout = 250 * time.Millisecond
	c := &Client{base: u, http: hc}
	dest := filepath.Join(t.TempDir(), "package")
	if err := c.DownloadPackage(context.Background(), "package", "action", dest); err != nil {
		t.Fatalf("ilerleyen indirme toplam süresi nedeniyle kesilmemeli: %v", err)
	}
	content, err := os.ReadFile(dest)
	if err != nil || string(content) != "xxxxx" {
		t.Fatalf("indirilen içerik = %q, hata = %v", content, err)
	}
}

func TestPackageDownloadResumesAfterStall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=3-" {
			w.Header().Set("Content-Range", "bytes 3-5/6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("def"))
			return
		}
		if r.Header.Get("Range") != "" {
			t.Errorf("beklenmeyen Range: %q", r.Header.Get("Range"))
		}
		_, _ = w.Write([]byte("abc"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	hc := server.Client()
	hc.Timeout = 200 * time.Millisecond
	c := &Client{base: u, http: hc}
	dest := filepath.Join(t.TempDir(), "package")
	if err := c.DownloadPackage(context.Background(), "package", "action", dest); err == nil {
		t.Fatal("duran ilk indirme hata döndürmeli")
	}
	part, err := os.ReadFile(dest + ".part")
	if err != nil || string(part) != "abc" {
		t.Fatalf("kısmi dosya = %q, hata = %v", part, err)
	}
	if err := c.DownloadPackage(context.Background(), "package", "action", dest); err != nil {
		t.Fatalf("indirme sürdürülemedi: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "abcdef" {
		t.Fatalf("indirilen içerik = %q, hata = %v", got, err)
	}
}

func TestPackageDownloadRejectsWrongContentRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes 0-2/6")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("abc"))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	c := &Client{base: u, http: server.Client()}
	dest := filepath.Join(t.TempDir(), "package")
	if err := os.WriteFile(dest+".part", []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.DownloadPackage(context.Background(), "package", "action", dest); err == nil {
		t.Fatal("yanlış başlangıç ofseti reddedilmeli")
	}
	part, err := os.ReadFile(dest + ".part")
	if err != nil || string(part) != "abc" {
		t.Fatalf("kısmi dosya değişmemeli: %q, hata = %v", part, err)
	}
}

func TestPackageDownloadRejectsMalformedContentRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes 3-invalid")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("def"))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	c := &Client{base: u, http: server.Client()}
	dest := filepath.Join(t.TempDir(), "package")
	if err := os.WriteFile(dest+".part", []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.DownloadPackage(context.Background(), "package", "action", dest); err == nil {
		t.Fatal("geçersiz Content-Range reddedilmeli")
	}
}

func TestValidContentRange(t *testing.T) {
	for _, tc := range []struct {
		value  string
		offset int64
		length int64
		want   bool
	}{
		{"bytes 3-5/6", 3, 3, true},
		{"bytes 3-5/*", 3, -1, true},
		{"bytes 3-invalid", 3, 3, false},
		{"bytes 3-2/6", 3, 0, false},
		{"bytes 3-6/6", 3, 4, false},
		{"bytes 3-5/6", 3, 2, false},
		{"bytes 3-5/6", 0, 3, false},
		{"bytes 9223372036854775808-9223372036854775809/*", 3, -1, false},
	} {
		if got := validContentRange(tc.value, tc.offset, tc.length); got != tc.want {
			t.Errorf("%q: sonuç %v, beklenen %v", tc.value, got, tc.want)
		}
	}
}
