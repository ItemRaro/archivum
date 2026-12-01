package wui

import "os"

// SystemLocale is the user's locale from the usual environment variables
// ("" when none is set; i18n.FromLocale then picks English). Windows has no
// such variables by default; there it falls back to English until the
// GetUserDefaultLocaleName call lands.
func SystemLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" && v != "POSIX" {
			return v
		}
	}
	return ""
}
