package account

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	db "presence/internal/account/accountdb"
)

// Supply a migrated disposable database to exercise migrations and idempotent seeding.
func TestAccountHTTP(t *testing.T) {
	url := os.Getenv("ACCOUNT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires a migrated disposable database")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	t.Setenv("SEED_ADMIN_PASSWORD", "test.account.integration.password")
	for i := 0; i < 2; i++ {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = Seed(ctx, tx); err != nil {
			tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	e := echo.New()
	public := e.Group("/api/v2")
	private := e.Group("/api/v2", Auth(pool))
	Register(public, private, pool, validator.New())
	request := func(method, path string, body any, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/v2"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d (%s), want %d", method, path, rec.Code, rec.Body, want)
		}
		return rec
	}
	login := func(username, password string) string {
		t.Helper()
		rec := request("POST", "/auth/login", map[string]string{"username": username, "password": password}, "", 200)
		var r struct {
			Token string `json:"access_token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || len(r.Token) != 43 {
			t.Fatal("invalid access token")
		}
		return r.Token
	}
	request("POST", "/auth/login", map[string]string{"username": "admin", "password": "wrong"}, "", 401)
	admin := login("admin", os.Getenv("SEED_ADMIN_PASSWORD"))
	suffix := randomToken()
	username := "test" + suffix
	password := randomToken()
	request("POST", "/users", map[string]any{"name": "Test", "role": "karyawan", "email": username + "@example.org", "username": username, "password": password}, admin, 201)
	q := db.New(pool)
	ctx := context.Background()
	created, err := q.ResetRecipient(ctx, username+"@example.org")
	if err != nil {
		t.Fatal(err)
	}
	profilePath := "/users/" + strconv.FormatInt(created.ID, 10)
	fields := map[string]any{"name": "Updated", "role": "karyawan", "email": username + "@example.org", "active": true, "user_code": suffix, "phone": "+628123", "address": "Bandung", "description": "Developer", "started_work_at": "2020-01-31", "profile_picture": nil}
	request("PUT", profilePath, fields, admin, 204)
	var profile map[string]any
	if err = json.Unmarshal(request("GET", profilePath, nil, admin, 200).Body.Bytes(), &profile); err != nil {
		t.Fatal(err)
	}
	for key, value := range fields {
		if profile[key] != value {
			t.Errorf("%s = %v, want %v", key, profile[key], value)
		}
	}
	employee := login(username, password)
	request("GET", "/me", nil, employee, 200)
	request("GET", "/users", nil, employee, 403)
	request("POST", "/auth/logout", nil, employee, 204)
	request("GET", "/me", nil, employee, 401)

	// Simulate the token delivered by the SMTP transport and exercise consumption through HTTP.

	u, err := q.ResetRecipient(ctx, username+"@example.org")
	if err != nil {
		t.Fatal(err)
	}
	reset := randomToken()
	if _, err = q.IssueReset(ctx, db.IssueResetParams{UserID: u.ID, Digest: digest(reset)}); err != nil {
		t.Fatal(err)
	}
	employee = login(username, password)
	next := randomToken()
	confirm := map[string]string{"token": reset, "new_password": next}
	request("POST", "/auth/recovery/confirm", confirm, "", 204)
	request("GET", "/me", nil, employee, 401)
	request("POST", "/auth/recovery/confirm", confirm, "", 400)
	login(username, next)
}
