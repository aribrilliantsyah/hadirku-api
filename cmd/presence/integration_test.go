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
	if err := pool.QueryRow(ctx, "SELECT id FROM users WHERE username='demo11'").Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	request("PUT", fmt.Sprintf("/users/%d/password", employeeID), `{"new_password":"sample-integration-password"}`, adminToken, 204)
	employeeToken := login("demo11")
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

	// Seeded hierarchy: demo04 (HRD, top) <- demo05 <- demo06 <- demo07, and demo06 <- demo08.
	ids := map[string]int64{}
	tokens := map[string]string{}
	for _, name := range []string{"demo04", "demo05", "demo06", "demo07", "demo08"} {
		var id int64
		if err := pool.QueryRow(ctx, "SELECT id FROM users WHERE username=$1", name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
		request("PUT", fmt.Sprintf("/users/%d/password", id), `{"new_password":"sample-integration-password"}`, adminToken, 204)
		tokens[name] = login(name)
	}
	submit := func(token, body string, status int) int64 {
		t.Helper()
		var s struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		}
		if raw := request("POST", "/submissions", body, token, status); status == 201 {
			if err := json.Unmarshal(raw, &s); err != nil {
				t.Fatal(err)
			}
		}
		return s.ID
	}
	decide := func(id int64, token, status string, want int) {
		t.Helper()
		request("POST", fmt.Sprintf("/submissions/%d/decision", id), fmt.Sprintf(`{"status":%q}`, status), token, want)
	}
	state := func(id int64) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, "SELECT status FROM submissions WHERE id=$1", id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	overtime := func(user string) string {
		return fmt.Sprintf(`{"kind":"overtime","work_date":"2029-03-01","reason":"Tutup buku","user_id":%d}`, ids[user])
	}
	// Overtime for someone with a supervisor comes from the direct supervisor only.
	submit(tokens["demo07"], `{"kind":"overtime","work_date":"2029-03-01","reason":"Tutup buku"}`, 403)
	submit(tokens["demo05"], overtime("demo07"), 403)
	submit(tokens["demo08"], overtime("demo07"), 403)
	submit(tokens["demo06"], `{"kind":"absence","work_date":"2029-03-01","reason":"Sakit","absence_type_id":1,"user_id":`+fmt.Sprint(ids["demo07"])+`}`, 403)
	ot := submit(tokens["demo06"], overtime("demo07"), 201)
	// The submitting supervisor's own level is skipped; demo05 then HRD demo04 decide in order.
	decide(ot, tokens["demo04"], "approved", 403)
	decide(ot, tokens["demo06"], "approved", 403)
	decide(ot, tokens["demo05"], "approved", 200)
	if state(ot) != "pending" {
		t.Fatal("overtime approved before HRD")
	}
	decide(ot, tokens["demo05"], "approved", 403)
	if raw := request("GET", "/approvals", "", tokens["demo04"], 200); !strings.Contains(string(raw), fmt.Sprintf(`"id":%d`, ot)) || !strings.Contains(string(raw), `"submitted_by_name":"Pengguna Demo 06"`) {
		t.Fatalf("HRD queue misses request: %s", raw)
	}
	if raw := request("GET", fmt.Sprintf("/submissions/%d/approvals", ot), "", tokens["demo07"], 200); !strings.Contains(string(raw), `"decided_by_name":"Pengguna Demo 05"`) {
		t.Fatalf("approval steps miss names: %s", raw)
	}
	if raw := request("GET", "/approvals/decided", "", tokens["demo05"], 200); !strings.Contains(string(raw), fmt.Sprintf(`"id":%d`, ot)) || !strings.Contains(string(raw), `"decision":"approved"`) {
		t.Fatalf("decided list of demo05: %s", raw)
	}
	decide(ot, tokens["demo04"], "approved", 200)
	if state(ot) != "approved" {
		t.Fatal("overtime not approved after the last step")
	}
	// Leave is self-service and climbs the whole chain; a rejection anywhere ends it.
	leave := submit(tokens["demo07"], `{"kind":"absence","work_date":"2029-03-02","reason":"Keluarga","absence_type_id":3}`, 201)
	decide(leave, tokens["demo05"], "approved", 403)
	decide(leave, tokens["demo06"], "approved", 200)
	decide(leave, tokens["demo05"], "rejected", 200)
	if state(leave) != "rejected" {
		t.Fatal("rejection did not close the request")
	}
	// A supervisor files their own overtime; demo05 reports to HRD demo04, which is the last step.
	own := submit(tokens["demo06"], `{"kind":"overtime","work_date":"2029-03-03","reason":"Migrasi"}`, 201)
	decide(own, tokens["demo04"], "approved", 403)
	decide(own, tokens["demo05"], "approved", 200)
	decide(own, tokens["demo04"], "approved", 200)
	// Top HRD approves their own leave; HRD under a supervisor would wait for that supervisor.
	top := submit(tokens["demo04"], `{"kind":"absence","work_date":"2029-03-04","reason":"Keluarga","absence_type_id":3}`, 201)
	decide(top, tokens["demo04"], "approved", 200)
	if state(top) != "approved" {
		t.Fatal("top HRD could not approve own request")
	}
	// A cycle in the hierarchy is refused.
	request("PUT", fmt.Sprintf("/users/%d", ids["demo04"]), fmt.Sprintf(`{"name":"Pengguna Demo 04","role":"hrd","email":"demo04@example.org","active":true,"supervisor_id":%d}`, ids["demo07"]), adminToken, 422)
	if raw := request("GET", "/team", "", tokens["demo06"], 200); !strings.Contains(string(raw), "demo07") || !strings.Contains(string(raw), "demo08") {
		t.Fatalf("team of demo06: %s", raw)
	}
	if raw := request("GET", "/me", "", tokens["demo07"], 200); !strings.Contains(string(raw), `"supervisor_name":"Pengguna Demo 06"`) {
		t.Fatalf("me of demo07: %s", raw)
	}

	// Lists page with limit/offset, report the full match count, and search on the server.
	type page struct {
		Items []struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			Username string `json:"username"`
			Status   string `json:"status"`
			Kind     string `json:"kind"`
		} `json:"items"`
		Total  int64 `json:"total"`
		Counts *struct {
			Everyone int64 `json:"everyone"`
			Missing  int64 `json:"missing"`
		} `json:"counts"`
	}
	list := func(path, token string) page {
		t.Helper()
		var p page
		if err := json.Unmarshal(request("GET", path, "", token, 200), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, second := list("/users?limit=7&sort=name", adminToken), list("/users?limit=7&offset=7&sort=name", adminToken)
	if first.Total != 20 || len(first.Items) != 7 || len(second.Items) != 7 || first.Items[6].ID == second.Items[0].ID {
		t.Fatalf("users pages: total %d, %d+%d items", first.Total, len(first.Items), len(second.Items))
	}
	if p := list("/users?q=DEMO0%35", adminToken); p.Total != 1 || p.Items[0].Username != "demo05" {
		t.Fatalf("user search is case-insensitive: %+v", p)
	}
	// LIKE wildcards in a search are literal text.
	if p := list("/users?q=%25", adminToken); p.Total != 0 {
		t.Fatalf("%% matched %d users", p.Total)
	}
	if p := list(fmt.Sprintf("/users?supervisor_id=%d", ids["demo06"]), adminToken); p.Total != 2 {
		t.Fatalf("reports of demo06: %d", p.Total)
	}
	if p := list("/users?role=hrd&active=true", adminToken); p.Total < 1 {
		t.Fatal("role filter found no HRD")
	}
	for _, bad := range []string{"limit=0", "limit=101", "offset=-1", "sort=password_hash", "role=root", "active=yes"} {
		request("GET", "/users?"+bad, "", adminToken, 422)
	}
	if p := list("/team?q=demo08", tokens["demo06"]); p.Total != 1 || p.Items[0].Username != "demo08" || p.Counts == nil || p.Counts.Everyone != 1 {
		t.Fatalf("team search: %+v", p)
	}
	if p := list("/team?limit=1", tokens["demo06"]); p.Total != 2 || len(p.Items) != 1 {
		t.Fatalf("team page: %+v", p)
	}
	if p := list("/submissions?scope=filed&kind=overtime", tokens["demo06"]); p.Total != 1 || p.Items[0].ID != ot {
		t.Fatalf("overtime filed by demo06: %+v", p)
	}
	if p := list("/submissions?scope=mine&status=rejected", tokens["demo07"]); p.Total != 1 || p.Items[0].ID != leave {
		t.Fatalf("rejected requests of demo07: %+v", p)
	}
	if p := list("/submissions?q=Migrasi", adminToken); p.Total != 1 || p.Items[0].ID != own {
		t.Fatalf("search by reason: %+v", p)
	}
	if p := list("/approvals/decided?decision=rejected", tokens["demo05"]); p.Total != 1 || p.Items[0].ID != leave {
		t.Fatalf("rejections by demo05: %+v", p)
	}
	if p := list("/attendance/monitor?state=missing&limit=5", adminToken); len(p.Items) > 5 || p.Counts == nil || p.Total != p.Counts.Missing {
		t.Fatalf("monitor missing: %+v", p)
	}
	var tree []struct {
		ID           int64  `json:"id"`
		SupervisorID *int64 `json:"supervisor_id"`
	}
	if err := json.Unmarshal(request("GET", "/users/hierarchy", "", adminToken, 200), &tree); err != nil || len(tree) != 7 {
		t.Fatalf("hierarchy has %d people: %v", len(tree), err)
	}
	request("GET", "/users/hierarchy", "", tokens["demo04"], 403)
}
