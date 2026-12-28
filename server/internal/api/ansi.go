package api

import "regexp"

// ansiSeq, uçbirim denetim dizileridir (CSI, OSC ve tek karakterli kaçışlar).
var ansiSeq = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][0-9A-B]|\x1b[=>78cDEHMNOZ]|[\x00-\x07\x0b\x0c\x0e-\x1a\x7f]`)

// stripANSI, oturum kaydını metin düzenleyicide okunabilir hale getirir.
func stripANSI(b []byte) []byte { return ansiSeq.ReplaceAll(b, nil) }
