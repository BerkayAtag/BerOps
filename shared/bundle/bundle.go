// Package bundle, konsoldan indirilen ajan kurulum paketine gömülen bağlantı bilgisidir.
// Paket çift tıklanarak veya parametresiz `msiexec /i` ile kurulduğunda ajan sunucu adresini,
// kayıt anahtarını ve CA parmak izini buradan okur.
package bundle

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

const (
	// Prefix, gömülü değerin başlangıcıdır.
	Prefix = "BEROPS1:"
	// Size, MSI'daki yer tutucunun sabit uzunluğudur; değer noktalarla bu uzunluğa tamamlanır.
	// MSI içindeki metin tablosunun boyutu böylece değişmez.
	Size = 1024
)

// Config, gömülen bağlantı bilgisidir.
type Config struct {
	Server string `json:"s"`
	Key    string `json:"k"`
	CAHash string `json:"c"`
}

// ErrEmpty, paketin özelleştirilmediğini (genel sürüm dosyası) belirtir.
var ErrEmpty = errors.New("kurulum paketi bağlantı bilgisi taşımıyor")

// Placeholder, özelleştirilmemiş paketteki değerdir.
func Placeholder() string { return Prefix + strings.Repeat(".", Size-len(Prefix)) }

// Encode, bilgiyi Size uzunluğunda metne çevirir.
func Encode(c Config) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	s := Prefix + base64.RawURLEncoding.EncodeToString(b)
	if len(s) > Size {
		return "", errors.New("bağlantı bilgisi pakete sığmıyor")
	}
	return s + strings.Repeat(".", Size-len(s)), nil
}

// Decode, metinden bilgiyi okur; yer tutucu ise ErrEmpty döner.
func Decode(s string) (Config, error) {
	var c Config
	s = strings.TrimSpace(s)
	body, ok := strings.CutPrefix(s, Prefix)
	if s == "" || (ok && strings.Trim(body, ".") == "") {
		return c, ErrEmpty
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(body, "."))
	if !ok || err != nil || json.Unmarshal(b, &c) != nil || c.Server == "" || c.Key == "" || c.CAHash == "" {
		return Config{}, errors.New("kurulum paketindeki bağlantı bilgisi okunamadı")
	}
	return c, nil
}
