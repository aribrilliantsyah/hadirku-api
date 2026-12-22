package report

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/xuri/excelize/v2"
	"presence/internal/listing"
	"presence/internal/report/reportdb"
)

type service struct {
	q   *reportdb.Queries
	v   *validator.Validate
	dir string
}

func Register(private *echo.Group, pool *pgxpool.Pool, v *validator.Validate, uploadDir string) {
	s := &service{reportdb.New(pool), v, uploadDir}
	private.POST("/uploads", s.upload)
	private.GET("/uploads/:id", s.download)
	private.GET("/recap", s.recap)
	g := private.Group("/reports", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if !staff(c) {
				return echo.NewHTTPError(403, "staff access required")
			}
			return next(c)
		}
	})
	g.POST("", s.create)
	g.GET("", s.list)
	g.GET("/:id", s.read)
	g.GET("/:id/export", s.export)
}
func staff(c *echo.Context) bool { return c.Get("role") == "admin" || c.Get("role") == "hrd" }
func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(404, "not found")
	}
	return err
}

type period struct {
	Start string `json:"start_date" validate:"omitempty,datetime=2006-01-02"`
	End   string `json:"end_date" validate:"omitempty,datetime=2006-01-02"`
}

func (p period) params(id int64) (reportdb.RecapParams, error) {
	var arg reportdb.RecapParams
	start, e1 := time.Parse(time.DateOnly, p.Start)
	end, e2 := time.Parse(time.DateOnly, p.End)
	if e1 != nil || e2 != nil || end.Before(start) || end.Sub(start) > 365*24*time.Hour {
		return arg, echo.NewHTTPError(422, "use a date range of 1 to 366 days")
	}
	return reportdb.RecapParams{UserFilter: id, StartDate: pgtype.Date{Time: start, Valid: true}, EndDate: pgtype.Date{Time: end, Valid: true}}, nil
}

func cutoffDate(month time.Time, day int) time.Time {
	last := month.AddDate(0, 1, -1).Day()
	return month.AddDate(0, 0, min(last, day)-1)
}
func (s *service) rangeParams(ctx context.Context, p period, month string, id int64) (reportdb.RecapParams, error) {
	if month != "" {
		date, err := time.Parse("2006-01", month)
		if err != nil || p.Start != "" || p.End != "" {
			return reportdb.RecapParams{}, echo.NewHTTPError(422, "use month or explicit dates")
		}
		day, err := s.q.OfficeCutoff(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return reportdb.RecapParams{}, echo.NewHTTPError(409, "office configuration required")
		}
		if err != nil {
			return reportdb.RecapParams{}, err
		}
		p = period{cutoffDate(date.AddDate(0, -1, 0), int(day)).Format(time.DateOnly), cutoffDate(date, int(day)).AddDate(0, 0, -1).Format(time.DateOnly)}
	}
	return p.params(id)
}

type summary struct {
	UserID          int64          `json:"user_id"`
	Name            string         `json:"name"`
	Present         int            `json:"present"`
	WFH             int            `json:"wfh"`
	WFO             int            `json:"wfo"`
	Late            int            `json:"late"`
	Absence         int            `json:"approved_absences"`
	WorkingDays     int            `json:"working_days"`
	Unexcused       int            `json:"unexcused"`
	FullTime        int            `json:"full_time"`
	AnnualLeave     int            `json:"annual_leave"`
	Sick            int            `json:"sick"`
	OtherAbsence    int            `json:"other_absence"`
	AbsenceTypes    map[string]int `json:"absence_types"`
	OvertimeMinutes int            `json:"overtime_minutes"`
}
type dataset struct {
	Summary []summary           `json:"summary"`
	Details []reportdb.RecapRow `json:"details"`
}

func summarize(rows []reportdb.RecapRow) dataset {
	result := dataset{Summary: []summary{}, Details: rows}
	for _, r := range rows {
		i := len(result.Summary) - 1
		if i < 0 || result.Summary[i].UserID != r.UserID {
			result.Summary = append(result.Summary, summary{UserID: r.UserID, Name: r.Name, AbsenceTypes: map[string]int{}})
			i++
		}
		s := &result.Summary[i]
		if r.Workday {
			s.WorkingDays++
			if !r.CheckIn.Valid && r.Absence == "" {
				s.Unexcused++
			}
		}
		if r.FullTime {
			s.FullTime++
		}
		if r.CheckIn.Valid {
			s.Present++
		}
		if r.Mode == "wfh" {
			s.WFH++
		}
		if r.Mode == "wfo" {
			s.WFO++
		}
		if r.LateMinutes > 0 {
			s.Late++
		}
		if r.Absence != "" {
			s.Absence++
			s.AbsenceTypes[r.Absence]++
			switch {
			case r.AnnualLeave:
				s.AnnualLeave++
			case strings.EqualFold(r.Absence, "Sakit"):
				s.Sick++
			default:
				s.OtherAbsence++
			}

		}
		if r.OvertimeStart.Valid && r.OvertimeEnd.Valid {
			s.OvertimeMinutes += int(r.OvertimeEnd.Time.Sub(r.OvertimeStart.Time).Minutes())
		}
	}
	return result
}
func (s *service) recap(c *echo.Context) error {
	id := c.Get("user_id").(int64)
	if staff(c) && c.QueryParam("user_id") != "" {
		var err error
		id, err = strconv.ParseInt(c.QueryParam("user_id"), 10, 64)
		if err != nil || id < 1 {
			return echo.NewHTTPError(422, "invalid user_id")
		}
	}
	arg, err := s.rangeParams(c.Request().Context(), period{c.QueryParam("start_date"), c.QueryParam("end_date")}, c.QueryParam("month"), id)
	if err != nil {
		return err
	}
	rows, err := s.q.Recap(c.Request().Context(), arg)
	if err != nil {
		return err
	}
	return c.JSON(200, summarize(rows))
}
func (s *service) create(c *echo.Context) error {
	var req struct {
		period
		Month string `json:"month"`
		Title string `json:"title" validate:"required,max=200"`
	}
	if c.Bind(&req) != nil || s.v.Struct(req) != nil {
		return echo.NewHTTPError(422, "invalid report")
	}
	arg, err := s.rangeParams(c.Request().Context(), req.period, req.Month, 0)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	rows, err := s.q.Recap(ctx, arg)
	if err != nil {
		return err
	}
	data, err := json.Marshal(summarize(rows))
	if err != nil {
		return err
	}
	id, err := s.q.SaveReport(ctx, reportdb.SaveReportParams{Title: req.Title, StartDate: arg.StartDate, EndDate: arg.EndDate, GeneratedBy: c.Get("user_id").(int64), Details: data})
	if err != nil {
		return err
	}
	return c.JSON(201, map[string]int64{"id": id})
}
func (s *service) list(c *echo.Context) error {
	p, err := listing.Parse(c, "newest")
	if err != nil {
		return err
	}
	var year pgtype.Int4
	if raw := c.QueryParam("year"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 9999 {
			return echo.NewHTTPError(422, "invalid_year")
		}
		year = pgtype.Int4{Int32: int32(n), Valid: true}
	}
	// start_date and end_date match a period exactly, to find the saved report for one month.
	start, err := listing.Date(c, "start_date")
	if err != nil {
		return err
	}
	end, err := listing.Date(c, "end_date")
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	rows, err := s.q.ListReports(ctx, reportdb.ListReportsParams{Q: p.Q, Year: year, StartDate: start, EndDate: end, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return err
	}
	total, err := s.q.CountReports(ctx, reportdb.CountReportsParams{Q: p.Q, Year: year, StartDate: start, EndDate: end})
	if err != nil {
		return err
	}
	return c.JSON(200, listing.Page[reportdb.ListReportsRow]{Items: rows, Total: total})
}
func (s *service) load(c *echo.Context) (reportdb.Report, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		return reportdb.Report{}, echo.NewHTTPError(422, "invalid report id")
	}
	r, err := s.q.ReadReport(c.Request().Context(), id)
	return r, dbError(err)
}
func (s *service) read(c *echo.Context) error {
	r, err := s.load(c)
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"id": r.ID, "title": r.Title, "start_date": r.StartDate, "end_date": r.EndDate, "generated_by": r.GeneratedBy, "generated_at": r.GeneratedAt, "data": json.RawMessage(r.Details)})
}
func timestamp(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format(time.RFC3339)
}
func (s *service) export(c *echo.Context) error {
	r, err := s.load(c)
	if err != nil {
		return err
	}
	var data dataset
	if err = json.Unmarshal(r.Details, &data); err != nil {
		return err
	}
	wb := excelize.NewFile()
	defer wb.Close()
	if err = wb.SetSheetName("Sheet1", "Summary"); err != nil {
		return err
	}
	if _, err = wb.NewSheet("Details"); err != nil {
		return err
	}
	put := func(sheet string, row int, values ...any) error {
		return wb.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &values)
	}
	if err = put("Summary", 1, "Employee ID", "Name", "Present", "WFO", "WFH", "Late", "Approved absences", "Overtime minutes", "Working days", "Unexcused", "Full days", "Annual leave", "Sick", "Other absences"); err != nil {
		return err
	}
	for i, s := range data.Summary {
		if err = put("Summary", i+2, s.UserID, s.Name, s.Present, s.WFO, s.WFH, s.Late, s.Absence, s.OvertimeMinutes, s.WorkingDays, s.Unexcused, s.FullTime, s.AnnualLeave, s.Sick, s.OtherAbsence); err != nil {
			return err
		}
	}
	if err = put("Details", 1, "Employee ID", "Name", "Date", "Mode", "Check in", "Check out", "Late minutes", "Absence", "Overtime start", "Overtime end"); err != nil {
		return err
	}
	for i, d := range data.Details {
		if err = put("Details", i+2, d.UserID, d.Name, d.WorkDate.Time.Format(time.DateOnly), d.Mode, timestamp(d.CheckIn), timestamp(d.CheckOut), d.LateMinutes, d.Absence, timestamp(d.OvertimeStart), timestamp(d.OvertimeEnd)); err != nil {
			return err
		}
	}
	buf, err := wb.WriteToBuffer()
	if err != nil {
		return err
	}
	c.Response().Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=report-%d.xlsx", r.ID))
	return c.Stream(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf)
}
