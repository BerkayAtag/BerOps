package catalog

import (
	"bytes"
	_ "embed"
)

// embedded, sürümle birlikte gelen katalogdur; internete çıkamayan sunucu bununla çalışır.
//
//go:embed data/katalog.json.gz
var embedded []byte

// Embedded, sunucuyla gelen katalogu döner.
func Embedded() (*File, error) { return Read(bytes.NewReader(embedded)) }
