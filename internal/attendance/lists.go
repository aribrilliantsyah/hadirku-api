package attendance

import (
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
	"presence/internal/listing"
)

// Every list here is paged with listing.Parse and answers {items, total}.
func (a api) listRoutes(g *echo.Group) {
	g.GET("/attendance", a.handler(a.history, 200, false))
	g.GET("/submissions", a.handler(a.requests, 200, false))
	g.GET("/approvals", a.handler(a.pending, 200, false))
	g.GET("/approvals/decided", a.handler(a.decided, 200, false))
	g.GET("/team", a.handler(a.team, 200, false))
	g.GET("/holidays", a.handler(a.holidays, 200, false))
}

var states = []string{"missing", "late", "present", "leave", "attended"}

// stateCounts answers the filter chips: every state under the current search.
type stateCounts struct {
	Everyone int64 `json:"everyone"`
	Missing  int64 `json:"missing"`
	Late     int64 `json:"late"`
	Present  int64 `json:"present"`
	Leave    int64 `json:"leave"`
}

func (a api) history(r request) (any, error) {
	p, err := listing.Parse(r.Context, "newest", "oldest")
	if err != nil {
		return nil, err
	}
	from, err := listing.Date(r.Context, "from")
	if err != nil {
		return nil, err
	}
	to, err := listing.Date(r.Context, "to")
	if err != nil {
		return nil, err
	}
	mode, err := listing.Enum(r.Context, "mode", "wfo", "wfh")
	if err != nil {
		return nil, err
	}
	arg := store.HistoryParams{UserID: r.user, FromDate: from, ToDate: to, Mode: listing.Text(mode), Sort: p.Sort, Off: p.Offset, Lim: p.Limit}
	items, err := a.q.History(r.ctx, arg)
	if err != nil {
		return nil, err
	}
	total, err := a.q.HistoryCount(r.ctx, store.HistoryCountParams{UserID: arg.UserID, FromDate: from, ToDate: to, Mode: arg.Mode})
	return listing.Page[store.Attendance]{Items: items, Total: total}, err
}

func (a api) requests(r request) (any, error) {
	p, err := listing.Parse(r.Context, "newest", "oldest", "work_date")
	if err != nil {
		return nil, err
	}
	scope, err := listing.Enum(r.Context, "scope", "all", "mine", "filed")
	if err != nil {
		return nil, err
	}
	if scope == "" {
		scope = "all"
	}
	kind, err := listing.Enum(r.Context, "kind", "absence", "overtime")
	if err != nil {
		return nil, err
	}
	status, err := listing.Enum(r.Context, "status", "pending", "approved", "rejected", "cancelled")
	if err != nil {
		return nil, err
	}
	from, err := listing.Date(r.Context, "from")
	if err != nil {
		return nil, err
	}
	to, err := listing.Date(r.Context, "to")
	if err != nil {
		return nil, err
	}
	person, err := listing.ID(r.Context, "user_id")
	if err != nil {
		return nil, err
	}
	arg := store.RequestsParams{Scope: scope, Viewer: r.user, AllUsers: r.manager, Kind: listing.Text(kind), Status: listing.Text(status),
		FromDate: from, ToDate: to, Person: person, Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit}
	items, err := a.q.Requests(r.ctx, arg)
	if err != nil {
		return nil, err
	}
	total, err := a.q.RequestsCount(r.ctx, store.RequestsCountParams{Scope: scope, Viewer: r.user, AllUsers: r.manager, Kind: arg.Kind, Status: arg.Status,
		FromDate: from, ToDate: to, Person: person, Q: p.Q})
	return listing.Page[store.RequestsRow]{Items: items, Total: total}, err
}

func (a api) pending(r request) (any, error) {
	p, err := listing.Parse(r.Context, "oldest", "newest", "work_date")
	if err != nil {
		return nil, err
	}
	kind, err := listing.Enum(r.Context, "kind", "absence", "overtime")
	if err != nil {
		return nil, err
	}
	arg := store.PendingApprovalsParams{Uid: r.user, Manager: r.manager, Kind: listing.Text(kind), Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit}
	items, err := a.q.PendingApprovals(r.ctx, arg)
	if err != nil {
		return nil, err
	}
	total, err := a.q.PendingApprovalsCount(r.ctx, store.PendingApprovalsCountParams{Uid: r.user, Manager: r.manager, Kind: arg.Kind, Q: p.Q})
	return listing.Page[store.PendingApprovalsRow]{Items: items, Total: total}, err
}

func (a api) decided(r request) (any, error) {
	p, err := listing.Parse(r.Context, "newest")
	if err != nil {
		return nil, err
	}
	kind, err := listing.Enum(r.Context, "kind", "absence", "overtime")
	if err != nil {
		return nil, err
	}
	decision, err := listing.Enum(r.Context, "decision", "approved", "rejected")
	if err != nil {
		return nil, err
	}
	me := pgtype.Int8{Int64: r.user, Valid: true}
	items, err := a.q.DecidedApprovals(r.ctx, store.DecidedApprovalsParams{Uid: me, Kind: listing.Text(kind), Decision: listing.Text(decision), Q: p.Q, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return nil, err
	}
	total, err := a.q.DecidedApprovalsCount(r.ctx, store.DecidedApprovalsCountParams{Uid: me, Kind: listing.Text(kind), Decision: listing.Text(decision), Q: p.Q})
	return listing.Page[store.DecidedApprovalsRow]{Items: items, Total: total}, err
}

// Team lists direct reports with today's status. Counts cover every state under
// the same search so a supervisor sees the whole team at a glance.
func (a api) team(r request) (any, error) {
	p, err := listing.Parse(r.Context, "name", "followup")
	if err != nil {
		return nil, err
	}
	state, err := listing.Enum(r.Context, "state", states...)
	if err != nil {
		return nil, err
	}
	lead := pgtype.Int8{Int64: r.user, Valid: true}
	items, err := a.q.Team(r.ctx, store.TeamParams{Lead: lead, State: listing.Text(state), Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return nil, err
	}
	c, err := a.q.TeamCounts(r.ctx, store.TeamCountsParams{Lead: lead, Q: p.Q})
	return struct {
		listing.Page[store.TeamRow]
		Counts stateCounts `json:"counts"`
	}{listing.Page[store.TeamRow]{Items: items, Total: filtered(stateCounts(c), state)}, stateCounts(c)}, err
}

func filtered(c stateCounts, state string) int64 {
	switch state {
	case "missing":
		return c.Missing
	case "late":
		return c.Late
	case "present":
		return c.Present
	case "leave":
		return c.Leave
	case "attended":
		return c.Present + c.Late
	}
	return c.Everyone
}

func (a api) holidays(r request) (any, error) {
	p, err := listing.Parse(r.Context, "date", "newest")
	if err != nil {
		return nil, err
	}
	var year pgtype.Int4
	if raw := r.QueryParam("year"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 9999 {
			return nil, echo.NewHTTPError(422, "invalid_year")
		}
		year = pgtype.Int4{Int32: int32(n), Valid: true}
	}
	items, err := a.q.Holidays(r.ctx, store.HolidaysParams{Year: year, Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return nil, err
	}
	total, err := a.q.HolidaysCount(r.ctx, store.HolidaysCountParams{Year: year, Q: p.Q})
	return listing.Page[store.OfficeHoliday]{Items: items, Total: total}, err
}
