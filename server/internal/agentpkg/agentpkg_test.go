package agentpkg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/BerkayAtag/BerOps/shared/bundle"
)

// fragmentedCFB, tek akışının sektörleri ters sırada duran bir bileşik dosya üretir.
func fragmentedCFB(stream []byte) []byte {
	const size = 512
	n := (len(stream) + size - 1) / size
	b := make([]byte, size*(3+n)) // başlık, FAT, dizin, akış sektörleri
	copy(b, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	le := binary.LittleEndian
	le.PutUint16(b[30:], 9)
	le.PutUint32(b[48:], 1)          // dizin sektörü
	le.PutUint32(b[56:], 4096)       // mini akış sınırı
	le.PutUint32(b[68:], endOfChain) // DIFAT yok
	for i := range 109 {
		le.PutUint32(b[76+i*4:], 0xFFFFFFFF)
	}
	le.PutUint32(b[76:], 0)
	fat := b[size : 2*size]
	for i := range size / 4 {
		le.PutUint32(fat[i*4:], 0xFFFFFFFF)
	}
	le.PutUint32(fat[0:], 0xFFFFFFFD)
	le.PutUint32(fat[4:], endOfChain)
	for i := range n {
		sect := uint32(2 + n - 1 - i)
		next := uint32(endOfChain)
		if i < n-1 {
			next = sect - 1
		}
		le.PutUint32(fat[sect*4:], next)
		copy(b[size*(int(sect)+1):], stream[i*size:min((i+1)*size, len(stream))])
	}
	e := b[2*size:]
	e[66] = 2
	le.PutUint32(e[116:], uint32(2+n-1))
	le.PutUint32(e[120:], uint32(len(stream)))
	return b
}

func TestMSIPatchesFragmentedStringTable(t *testing.T) {
	stream := append(bytes.Repeat([]byte("Metin"), 777), bundle.Placeholder()...)
	stream = append(stream, bytes.Repeat([]byte("Son"), 900)...)
	src := fragmentedCFB(stream)
	if bytes.Contains(src, []byte(bundle.Placeholder())) {
		t.Fatal("yer tutucu dosyada parçalı olmalı")
	}
	want := bundle.Config{Server: "https://ber.ornek.local:52311", Key: "berreg_abc", CAHash: "sha256:00"}
	out, err := MSI(src, want)
	if err != nil || len(out) != len(src) {
		t.Fatalf("MSI: %v", err)
	}
	streams, _ := streamOffsets(out)
	got := make([]byte, len(streams[0]))
	for i, o := range streams[0] {
		got[i] = out[o]
	}
	c, err := bundle.Decode(string(got[3885 : 3885+bundle.Size]))
	if err != nil || c != want {
		t.Errorf("gömülen bilgi = %+v, %v", c, err)
	}
	if !bytes.HasPrefix(got, stream[:3885]) || !bytes.HasSuffix(got, stream[3885+bundle.Size:]) {
		t.Error("yer tutucu dışındaki veri değişmemeli")
	}
	if _, err := MSI(fragmentedCFB(bytes.Repeat([]byte("x"), 5000)), want); !errors.Is(err, ErrNoPlaceholder) {
		t.Errorf("eski paket: %v", err)
	}
	for _, bad := range [][]byte{nil, []byte("MZ"), src[:700]} {
		if _, err := MSI(bad, want); err == nil {
			t.Error("bozuk dosya reddedilmeli")
		}
	}
}

func TestPKGAndBundle(t *testing.T) {
	want := bundle.Config{Server: "https://s:52311", Key: "k", CAHash: "sha256:1"}
	out, err := PKG([]byte("xar!veri"), want)
	if err != nil || !bytes.HasPrefix(out, []byte("xar!veri\n"+bundle.Prefix)) {
		t.Fatalf("PKG: %v", err)
	}
	if c, err := bundle.Decode(string(out[9:])); err != nil || c != want {
		t.Errorf("çözülen = %+v, %v", c, err)
	}
	if _, err := PKG([]byte("zip"), want); err == nil {
		t.Error("pkg olmayan dosya reddedilmeli")
	}
	if len(bundle.Placeholder()) != bundle.Size {
		t.Error("yer tutucu uzunluğu sabit olmalı")
	}
	for _, s := range []string{"", bundle.Placeholder()} {
		if _, err := bundle.Decode(s); !errors.Is(err, bundle.ErrEmpty) {
			t.Errorf("boş paket: %v", err)
		}
	}
	if _, err := bundle.Decode("BEROPS1:bozuk!"); err == nil || errors.Is(err, bundle.ErrEmpty) {
		t.Errorf("bozuk bilgi: %v", err)
	}
}
