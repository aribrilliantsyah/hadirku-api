package attendance

import (
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
	"presence/internal/listing"
)

func jakartaNow() time.Time { return time.Now().In(time.FixedZone("WIB", 7*60*60)) }
func (a api) dashboardRoutes(g *echo.Group) {
	g.GET("/attendance/today", a.handler(a.today, 200, false))
	g.GET("/dashboard", a.handler(a.dashboard, 200, false))
	g.GET("/attendance/monitor", a.handler(a.monitor, 200, true))
	g.GET("/leave-balances", a.handler(a.balances, 200, true))
}

// Monitor pages everyone's status on a day; counts cover every state under the same search.
func (a api) monitor(r request) (any, error) {
	p, err := listing.Parse(r.Context, "followup", "name", "check_in", "late")
	if err != nil {
		return nil, err
	}
	day := r.QueryParam("date")
	if day == "" {
		day = jakartaNow().Format(time.DateOnly)
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return nil, echo.NewHTTPError(422, "invalid_date")
	}
	state, err := listing.Enum(r.Context, "state", states...)
	if err != nil {
		return nil, err
	}
	items, err := a.q.Monitor(r.ctx, store.MonitorParams{Day: day, State: listing.Text(state), Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return nil, err
	}
	c, err := a.q.MonitorCounts(r.ctx, store.MonitorCountsParams{Day: day, Q: p.Q})
	return struct {
		listing.Page[store.MonitorRow]
		Counts stateCounts `json:"counts"`
	}{listing.Page[store.MonitorRow]{Items: items, Total: filtered(stateCounts(c), state)}, stateCounts(c)}, err
}

func (a api) balances(r request) (any, error) {
	p, err := listing.Parse(r.Context, "name", "remaining")
	if err != nil {
		return nil, err
	}
	year := jakartaNow().Year()
	if raw := r.QueryParam("year"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 9999 {
			return nil, echo.NewHTTPError(422, "invalid_year")
		}
		year = n
	}
	items, err := a.q.EmployeeBalances(r.ctx, store.EmployeeBalancesParams{Year: int32(year), Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return nil, err
	}
	total, err := a.q.EmployeeBalancesCount(r.ctx, p.Q)
	return listing.Page[store.EmployeeBalancesRow]{Items: items, Total: total}, err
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
