package attendance

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"presence/migrations"
)

func TestWorkdayAndApproval(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	schema := fmt.Sprintf("attendance_test_%d", time.Now().UnixNano())
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	config, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, config)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	for _, name := range []string{"00001_accounts.sql", "00002_attendance.sql", "00005_hierarchy.sql"} {
		raw, e := migrations.Files.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, strings.Split(string(raw), "-- +goose Down")[0]); e != nil {
			t.Fatal(e)
		}
	}
	if e := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return Seed(ctx, tx) }); e != nil {
		t.Fatal(e)
	}
	_, e = pool.Exec(ctx, "INSERT INTO users(username,name,role,email,password_hash,can_wfh) VALUES('ada','Ada','karyawan','a@example.org','unused',true),('mgr','Manager','hrd','b@example.org','unused',false)")
	if e != nil {
		t.Fatal(e)
	}
	app := echo.New()
	group := app.Group("")
	var actor int64 = 1
	group.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", actor)
			role := "karyawan"
			if actor == 2 {
				role = "hrd"
			}
			c.Set("role", role)
			return next(c)
		}
	})
	Register(group, pool, validator.New())
	request := func(method, route, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, route, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d want %d: %s", route, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	call := func(route, body string, want int) { t.Helper(); request("POST", route, body, want) }
	if body := request("GET", "/attendance/today", "", 200); !strings.Contains(body, `"attendance":null`) {
		t.Fatal(body)
	}
	request("GET", "/attendance/monitor", "", 403)
	request("GET", "/dashboard", "", 200)
	call("/attendance/check-in", `{"mode":"wfo","latitude":1,"longitude":1}`, 422)
	call("/attendance/check-in", `{"mode":"wfo"}`, 422)
	// A device clock must never determine the stored punch or its work date.
	var before time.Time
	if err := pool.QueryRow(ctx, "SELECT now()").Scan(&before); err != nil {
		t.Fatal(err)
	}
	loc := `{"mode":"wfh","latitude":0,"longitude":0,"check_in":"2000-01-01T08:00:00Z","work_date":"2000-01-01"}`
	out := `{"latitude":0,"longitude":0,"check_out":"2099-01-01T17:00:00Z"}`
	call("/attendance/check-in", loc, 201)
	call("/attendance/check-in", loc, 409)
	call("/attendance/check-out", out, 200)
	call("/attendance/check-out", out, 409)
	var serverTimed bool
	err := pool.QueryRow(ctx, `SELECT check_in >= $1 AND check_out BETWEEN check_in AND now()
		AND work_date = (check_in AT TIME ZONE 'Asia/Jakarta')::date
		FROM attendance WHERE user_id = 1`, before).Scan(&serverTimed)
	if err != nil || !serverTimed {
		t.Fatalf("expected PostgreSQL punch times and Jakarta work date: %v", err)
	}
	call("/submissions", `{"kind":"absence","work_date":"2030-01-08","reason":"family","absence_type_id":2}`, 201)
	call("/submissions/1/decision", `{"status":"approved"}`, 403)
	actor = 2
	call("/submissions/1/decision", `{"status":"approved"}`, 200)
	call("/submissions/1/decision", `{"status":"approved"}`, 409)

	if body := request("GET", "/attendance/monitor", "", 200); !strings.Contains(body, "Ada") {
		t.Fatal(body)
	}
	if body := request("GET", "/leave-balances?year=2030", "", 200); !strings.Contains(body, `"remaining":11`) {
		t.Fatal(body)
	}
	request("PUT", "/office", `{"name":"hq","radius_m":2,"cutoff_day":32,"starts":"08:00","ends":"17:00"}`, 422)
	request("PUT", "/office", `{"name":"hq","radius_m":2,"cutoff_day":2,"starts":"18:00","ends":"17:00"}`, 422)

	settings := request("GET", "/office", "", 200)
	request("PUT", "/office", settings, 200)
	actor = 1
	call("/submissions", fmt.Sprintf(`{"kind":"overtime","work_date":%q,"reason":"release"}`, jakartaNow().Format(time.DateOnly)), 201)
	call("/overtime/start", "", 409)
	actor = 2
	call("/submissions/2/decision", `{"status":"approved"}`, 200)
	actor = 1
	call("/overtime/start", "", 200)
	call("/overtime/start", "", 409)
	call("/overtime/2/end", "", 200)
	call("/overtime/2/end", "", 409)
}
