package settings

import (
	"os"
	"strings"
)

// IsDev reports whether env (a ZV_ENV value) names a development
// instance: "dev" or "development", case-insensitive, surrounding
// space ignored. Anything else, including empty, is non-dev, so the
// dev-only shortcuts stay off on a default-config self-host.
func IsDev(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "dev", "development":
		return true
	}
	return false
}

// IsDevEnv reports whether the process runs as a development instance
// per the ZV_ENV environment variable. See IsDev.
func IsDevEnv() bool { return IsDev(os.Getenv("ZV_ENV")) }
