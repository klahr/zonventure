package payments

import (
	"strings"
	"testing"
)

func TestValidateProvider(t *testing.T) {
	cases := []struct {
		name, provider string
		dev            bool
		key, hook      string
		wantErr        string
	}{
		{"default unconfigured", "", false, "", "", ""},
		{"stripe live prod", "stripe", false, "sk_live_x", "whsec", ""},
		{"stripe test key prod", " Stripe ", false, "sk_test_x", "whsec", "test-mode key"},
		{"restricted test key prod", "", false, "rk_test_x", "whsec", "test-mode key"},
		{"test key without webhook", "", false, "sk_test_x", "", ""},
		{"stripe test key dev", "", true, "sk_test_x", "whsec", ""},
		{"simulated prod", "simulated", false, "", "", "requires ZV_ENV=dev"},
		{"simulated dev", "SIMULATED", true, "", "", ""},
		{"unknown", "mollie", true, "", "", "unknown ZV_PAYMENTS_PROVIDER"},
	}
	for _, c := range cases {
		err := ValidateProvider(c.provider, c.dev, c.key, c.hook)
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: err = %v, want containing %q", c.name, err, c.wantErr)
		}
	}
}
