// Package agentpkg, ajan kurulum paketlerini (Windows MSI, macOS PKG) sunucu adresi ve kayıt
// anahtarıyla özelleştirir; indirilen dosya parametresiz kurulur.
package agentpkg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"

	"github.com/BerkayAtag/BerOps/shared/bundle"
)

// ErrNoPlaceholder, paketin gömülü yapılandırmayı desteklemeyen eski bir sürüm olduğunu belirtir.
var ErrNoPlaceholder = errors.New("bu ajan paketi gömülü yapılandırmayı desteklemiyor (BerOps 1.4 veya sonrası gerekir)")

// PKG, bilgiyi paketin sonuna ekler. xar arşivi içindekiler tablosuyla okunduğundan sondaki
// ek veri yok sayılır; kurulum betiği kendi paket dosyasının sonunu okur.
func PKG(src []byte, c bundle.Config) ([]byte, error) {
	if !bytes.HasPrefix(src, []byte("xar!")) {
		return nil, errors.New("dosya bir macOS kurulum paketi değil")
	}
	v, err := bundle.Encode(c)
	if err != nil {
		return nil, err
	}
	out := slices.Grow(append([]byte(nil), src...), len(v)+2)
	out = append(out, '\n')
	out = append(out, v...)
	return append(out, '\n'), nil
}

// MSI, metin tablosundaki yer tutucuyu aynı uzunluktaki değerle değiştirir. MSI bir OLE
// bileşik dosyasıdır; metin tablosunun sektörleri dosyada ardışık olmayabileceğinden yer
// tutucu akış içinde aranır ve bayt bayt dosya konumlarına çevrilir.
func MSI(src []byte, c bundle.Config) ([]byte, error) {
	v, err := bundle.Encode(c)
	if err != nil {
		return nil, err
	}
	streams, err := streamOffsets(src)
	if err != nil {
		return nil, err
	}
	mark := []byte(bundle.Placeholder())
	out := append([]byte(nil), src...)
	found := false
	for _, off := range streams {
		data := make([]byte, len(off))
		for i, o := range off {
			data[i] = src[o]
		}
		if at := bytes.Index(data, mark); at >= 0 {
			for i := range len(v) {
				out[off[at+i]] = v[i]
			}
			found = true
		}
	}
	if !found {
		return nil, ErrNoPlaceholder
	}
	return out, nil
}

var errCFB = errors.New("MSI dosyası okunamadı")

const (
	endOfChain = 0xFFFFFFFE
	maxRegular = 0xFFFFFFFA
	// maxStringStream'den büyük akışlar (gömülü CAB) metin tablosu değildir; taranmaz.
	maxStringStream = 4 << 20
)

// streamOffsets, bileşik dosyadaki orta boy akışların bayt → dosya konumu eşlemesini döner.
func streamOffsets(b []byte) (list [][]int, err error) {
	defer func() {
		if recover() != nil { // sınır dışı sektör: bozuk dosya
			list, err = nil, errCFB
		}
	}()
	if len(b) < 512 || !bytes.Equal(b[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return nil, errCFB
	}
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	shift := binary.LittleEndian.Uint16(b[30:])
	if shift != 9 && shift != 12 {
		return nil, errCFB
	}
	size := 1 << shift
	pos := func(sect uint32) int { return (int(sect) + 1) * size }

	// FAT sektörleri: ilk 109'u başlıkta, kalanı DIFAT zincirinde.
	var fat []uint32
	addFAT := func(sect uint32) {
		for i := 0; i < size; i += 4 {
			fat = append(fat, u32(pos(sect)+i))
		}
	}
	for i := range 109 {
		if s := u32(76 + i*4); s <= maxRegular {
			addFAT(s)
		}
	}
	for s, n := u32(68), 0; s <= maxRegular && n < 1<<16; n++ {
		for i := 0; i < size-4; i += 4 {
			if f := u32(pos(s) + i); f <= maxRegular {
				addFAT(f)
			}
		}
		s = u32(pos(s) + size - 4)
	}
	chain := func(start uint32, limit int) []int {
		var off []int
		for s := start; s <= maxRegular && len(off) < limit; s = fat[s] {
			for i := range size {
				off = append(off, pos(s)+i)
			}
		}
		return off
	}
	dir := chain(u32(48), len(b))
	miniCutoff := int(u32(56))
	at := func(e, i int) byte { return b[dir[e+i]] }
	for e := 0; e+128 <= len(dir); e += 128 {
		if at(e, 66) != 2 {
			continue
		}
		var raw [8]byte
		for i := range raw {
			raw[i] = at(e, 116+i)
		}
		start, n := binary.LittleEndian.Uint32(raw[:4]), int(binary.LittleEndian.Uint32(raw[4:]))
		if n < miniCutoff || n > maxStringStream || n < bundle.Size {
			continue
		}
		off := chain(start, n)
		if len(off) < n {
			return nil, errCFB
		}
		list = append(list, off[:n])
	}
	return list, nil
}
