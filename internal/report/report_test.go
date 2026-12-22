package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/labstack/echo/v5"
	"github.com/pressly/goose/v3"
	"github.com/xuri/excelize/v2"
	"presence/internal/report/reportdb"
	"presence/migrations"
)

func TestPeriodLimits(t *testing.T) {
	for _, p := range []period{{"", "2020-01-01"}, {"2025-06-01", "2025-05-30"}, {"2024-01-01", "2025-01-01"}} {
		if _, err := p.params(1); err == nil {
			t.Fatal(p)
		}
	}
}

func TestReportAndUpload(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires TEST_DATABASE_URL")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("report_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, "INSERT INTO users (username,name,role,email,password_hash) VALUES ('one','One','karyawan','one','x'),('two','Two','hrd','two','x')")
	if err != nil {
		t.Fatal(err)
	}
	api := echo.New()
	id := int64(1)
	role := "karyawan"
	group := api.Group("", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error { c.Set("user_id", id); c.Set("role", role); return next(c) }
	})
	Register(group, pool, validator.New(), t.TempDir())
	call := func(method, path, ct string, body []byte, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", ct)
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, res.Code, res.Body.String())
		}
		return res.Body.Bytes()
	}
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	f, err := w.CreateFormFile("file", "doc.pdf")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("%PDF-1.4\n"))
	w.Close()
	var file struct{ ID string }
	if err = json.Unmarshal(call("POST", "/uploads", w.FormDataContentType(), form.Bytes(), 201), &file); err != nil {
		t.Fatal(err)
	}
	call("GET", "/uploads/"+file.ID, "", nil, 200)
	id = 2
	call("GET", "/uploads/"+file.ID, "", nil, 404)
	if _, err = pool.Exec(ctx, "UPDATE users SET profile_picture=$1 WHERE id=$2", file.ID, id); err != nil {
		t.Fatal(err)
	}
	call("GET", "/uploads/"+file.ID, "", nil, 200)
	call("GET", "/reports", "", nil, 403)
	role = "hrd"
	call("POST", "/reports", "application/json", []byte(`{"title":"Weekly","start_date":"2026-12-01","end_date":"2026-12-07"}`), 201)
	data := call("GET", "/reports/1", "", nil, 200)
	if !strings.Contains(string(data), `"working_days":5`) && !strings.Contains(string(data), `"working_days": 5`) {
		t.Fatal(string(data))
	}
	wb, err := excelize.OpenReader(bytes.NewReader(call("GET", "/reports/1/export", "", nil, 200)))
	if err != nil {
		t.Fatal(err)
	}
	defer wb.Close()
	if cell, err := wb.GetCellValue("Summary", "B2"); err != nil || cell != "One" {
		t.Fatal(cell, err)
	}
}

func TestCutoffAndSummary(t *testing.T) {
	march := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	if got := cutoffDate(march.AddDate(0, -1, 0), 31).Day(); got != 28 {
		t.Fatal(got)
	}
	stamp := pgtype.Timestamptz{Valid: true, Time: march}
	rows := []reportdb.RecapRow{
		{UserID: 1, Workday: true, FullTime: true, CheckIn: stamp, Mode: "wfh", LateMinutes: 3},
		{UserID: 1, Workday: true, Absence: "Cuti Tahunan", AnnualLeave: true},
		{UserID: 1, Workday: true, Absence: "Sakit"},
		{UserID: 1, Workday: true, Absence: "Acara Keluarga"},
		{UserID: 1, Workday: true}, {UserID: 1, Workday: false},
	}
	r := summarize(rows).Summary[0]
	if r.WorkingDays != 5 || r.Unexcused != 1 || r.AnnualLeave != 1 || r.Sick != 1 || r.OtherAbsence != 1 || r.Absence != 3 || r.FullTime != 1 || r.WFH != 1 || r.Late != 1 {
		t.Fatal(r)
	}
}
