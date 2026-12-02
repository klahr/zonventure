package payments

import (
	"fmt"
	"strings"
)

// ValidateProvider is the startup policy for the configured payments
// provider (ZV_PAYMENTS_PROVIDER). name is matched case-insensitively;
// empty means "stripe" (auto: wired when both Stripe secrets are set).
// It refuses:
//   - an unknown provider name, rather than silently disabling payments;
//   - "simulated" outside a dev instance, since it auto-confirms every
//     checkout without taking money;
//   - a Stripe test-mode key outside a dev instance, since it would
//     fulfil orders nobody paid for.
//
// cmd/server calls it before anything else and exits on error;
// server.New calls it again and panics, so a misconfigured embedder
// can't skip the gate.
func ValidateProvider(name string, dev bool, secretKey, webhookSecret string) error {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "simulated":
		if !dev {
			return fmt.Errorf("ZV_PAYMENTS_PROVIDER=simulated requires ZV_ENV=dev (refusing to wire fake payments outside a dev environment)")
		}
	case "stripe", "":
		if secretKey != "" && webhookSecret != "" && IsStripeTestKey(secretKey) && !dev {
			return fmt.Errorf("ZV_STRIPE_SECRET_KEY is a Stripe test-mode key but ZV_ENV is not dev (refusing to take test-mode payments outside a dev environment)")
		}
	default:
		return fmt.Errorf("unknown ZV_PAYMENTS_PROVIDER %q (valid: stripe, simulated)", name)
	}
	return nil
}

// IsStripeTestKey reports whether key is a Stripe test-mode secret or
// restricted key.
func IsStripeTestKey(key string) bool {
	return strings.HasPrefix(key, "sk_test_") || strings.HasPrefix(key, "rk_test_")
}
