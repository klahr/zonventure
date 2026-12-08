package auth_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/klahr/zonventure/internal/auth"
	"github.com/klahr/zonventure/internal/dbtest"
)

// A password-less account (SSO user, pending invitee, imported member)
// must answer a password login exactly like a wrong password, so the
// login form can't be used to find accounts to take over, and the
// attempt must not set a password or mint a session.
func TestLogin_PasswordlessAccountLooksLikeBadCredentials(t *testing.T) {
	t.Parallel()
	db, cleanup := dbtest.Open(t)
	defer cleanup()
	userID, _ := seedOpenUser(t, db, "victim@example.com", "", 1)
	h := &auth.Handlers{DB: db, Limiter: auth.NewLoginLimiter()}

	login := func(ident string) *httptest.ResponseRecorder {
		body := `{"username":"` + ident + `","password":"Attacker-Pass-1"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.Login(rec, req)
		return rec
	}

	missing := login("nobody@example.com")
	passwordless := login("victim@example.com")
	if passwordless.Code != http.StatusUnauthorized || passwordless.Code != missing.Code {
		t.Fatalf("password-less login = %d, unknown user = %d; want both 401", passwordless.Code, missing.Code)
	}
	if passwordless.Body.String() != missing.Body.String() {
		t.Errorf("bodies differ:\n password-less: %s\n unknown:       %s", passwordless.Body, missing.Body)
	}
	for _, c := range passwordless.Result().Cookies() {
		if c.Name == auth.CookieName {
			t.Fatal("session cookie set for a password-less account")
		}
	}
	var hash sql.NullString
	if err := db.QueryRow(`SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash.Valid {
		t.Error("login attempt set a password on a password-less account")
	}
}
