package settings

import "testing"

func TestIsDev(t *testing.T) {
	for env, want := range map[string]bool{
		"dev": true, " dev ": true, "DEVELOPMENT": true,
		"": false, "production": false, "staging": false, "devel": false,
	} {
		if got := IsDev(env); got != want {
			t.Errorf("IsDev(%q) = %v, want %v", env, got, want)
		}
	}
}

func TestIsDevEnv(t *testing.T) {
	t.Setenv("ZV_ENV", " Dev")
	if !IsDevEnv() {
		t.Fatal("ZV_ENV=\" Dev\" should count as dev")
	}
	t.Setenv("ZV_ENV", "")
	if IsDevEnv() {
		t.Fatal("empty ZV_ENV should not count as dev")
	}
}
