package attendance

import (
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
)

func jakartaNow() time.Time { return time.Now().In(time.FixedZone("WIB", 7*60*60)) }
func (a api) dashboardRoutes(g *echo.Group) {
	g.GET("/attendance/today", a.handler(a.today, 200, false))
	g.GET("/dashboard", a.handler(a.dashboard, 200, false))
	g.GET("/attendance/monitor", a.handler(func(r request) (any, error) {
		day := r.QueryParam("date")
		if day == "" {
			day = jakartaNow().Format(time.DateOnly)
		}
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return nil, echo.NewHTTPError(422, "invalid_date")
		}
		return a.q.Monitor(r.ctx, day)
	}, 200, true))
	g.GET("/leave-balances", a.handler(func(r request) (any, error) {
		year := jakartaNow().Year()
		if raw := r.QueryParam("year"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 9999 {
				return nil, echo.NewHTTPError(422, "invalid_year")
			}
			year = n
		}
		return a.q.EmployeeBalances(r.ctx, int32(year))
	}, 200, true))
}
func (a api) today(r request) (any, error) {
	var entry *store.Attendance
	row, err := a.q.Today(r.ctx, r.user)
	if err == nil {
		entry = &row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	requests, err := a.q.TodayRequests(r.ctx, r.user)
	return map[string]any{"attendance": entry, "submissions": requests}, err
}
func (a api) dashboard(r request) (any, error) {
	year := int32(jakartaNow().Year())
	counts, err := a.q.Dashboard(r.ctx, store.DashboardParams{UserID: r.user, Year: year})
	if err != nil {
		return nil, err
	}
	balance, err := a.q.Balance(r.ctx, store.BalanceParams{UserID: r.user, Year: year})
	return map[string]any{"year": year, "remaining_leave": balance, "approved_absence_days": counts.AbsenceDays, "approved_overtime_days": counts.OvertimeDays}, err
}
