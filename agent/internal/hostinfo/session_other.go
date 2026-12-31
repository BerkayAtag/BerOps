//go:build !windows && !darwin

package hostinfo

import "time"

// Desteklenmeyen platformlarda (geliştirme amaçlı Linux) bu bilgiler bilinmiyor sayılır.
func readLoggedInUser() *string { return nil }

func readHardware() Hardware { return Hardware{} }

func readBootTime() *time.Time { return nil }
