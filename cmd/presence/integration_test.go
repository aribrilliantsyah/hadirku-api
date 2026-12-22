package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Each run creates its own schema. TEST_DATABASE_URL must allow CREATE SCHEMA.
func TestBootstrapAndLogin(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration test")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := pgx.Identifier{fmt.Sprintf("presence_test_%d", time.Now().UnixNano())}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("PGOPTIONS", "-c search_path="+strings.Trim(schema, "\""))
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("SEED_ADMIN_PASSWORD", "sample-integration-password")
	for _, cmd := range []string{"migrate", "migrate", "seed", "seed"} {
		if err := run(ctx, []string{cmd}); err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var users, offices, types int
	err = pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM office_config),(SELECT count(*) FROM absence_types)").Scan(&users, &offices, &types)
	if err != nil || users != 20 || offices != 1 || types != 3 {
		t.Fatalf("seed counts = %d/%d/%d, error %v", users, offices, types, err)
	}
	api := router(config{UploadDir: t.TempDir()}, pool)
	request := func(method, path, body, token string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v2"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, res.Code, status, res.Body.String())
		}
		return res.Body.Bytes()
	}
	login := func(name string) string {
		t.Helper()
		body := request("POST", "/auth/login", fmt.Sprintf(`{"username":%q,"password":"sample-integration-password"}`, name), "", 200)
		var session struct {
			Token string `json:"access_token"`
		}
		if err := json.Unmarshal(body, &session); err != nil || session.Token == "" {
			t.Fatal("missing session")
		}
		return session.Token
	}
	request("POST", "/auth/login", `{"username":"admin","password":"incorrect"}`, "", 401)
	adminToken := login("admin")
	var employeeID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM users WHERE username='demo05'").Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	request("PUT", fmt.Sprintf("/users/%d/password", employeeID), `{"new_password":"sample-integration-password"}`, adminToken, 204)
	employeeToken := login("demo05")
	request("GET", "/users", "", employeeToken, 403)
	request("GET", "/office", "", "", 401)
	location := `{"latitude":0,"longitude":0,"mode":"wfo"}`
	request("POST", "/attendance/check-in", location, employeeToken, 201)
	request("POST", "/attendance/check-in", location, employeeToken, 409)
	request("POST", "/attendance/check-out", `{"latitude":0,"longitude":0}`, employeeToken, 200)
	body := request("POST", "/submissions", `{"work_date":"2029-01-02","kind":"absence","absence_type_id":2,"reason":"Cuti keluarga"}`, employeeToken, 201)
	var submission struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &submission); err != nil {
		t.Fatal(err)
	}
	decision := fmt.Sprintf("/submissions/%d/decision", submission.ID)
	request("POST", decision, `{"status":"approved"}`, employeeToken, 403)
	request("POST", decision, `{"status":"approved"}`, adminToken, 200)
	request("POST", decision, `{"status":"approved"}`, adminToken, 409)
	reportBody := request("POST", "/reports", `{"title":"Laporan integrasi","start_date":"2029-01-02","end_date":"2029-01-02"}`, adminToken, 201)
	var report struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(reportBody, &report); err != nil {
		t.Fatal(err)
	}
	export := fmt.Sprintf("/reports/%d/export", report.ID)
	request("GET", export, "", employeeToken, 403)
	if bytes := request("GET", export, "", adminToken, 200); !strings.HasPrefix(string(bytes), "PK") {
		t.Fatal("invalid XLSX signature")
	}
}
