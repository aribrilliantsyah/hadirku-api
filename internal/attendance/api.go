package attendance

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
)

type api struct {
	q    *store.Queries
	pool *pgxpool.Pool
	v    *validator.Validate
}
type request struct {
	*echo.Context
	ctx     context.Context
	user    int64
	manager bool
	v       *validator.Validate
}

func (r request) body(dst any) error {
	if err := r.Bind(dst); err != nil {
		return echo.NewHTTPError(400, "invalid_body")
	}
	if err := r.v.Struct(dst); err != nil {
		return echo.NewHTTPError(422, "invalid_fields")
	}
	return nil
}
func (r request) id() (int64, error) {
	id, e := strconv.ParseInt(r.Param("id"), 10, 64)
	if e != nil || id <= 0 {
		return 0, echo.NewHTTPError(400, "invalid_id")
	}
	return id, nil
}

type action func(request) (any, error)

func (a api) handler(fn action, status int, managerOnly bool) echo.HandlerFunc {
	return func(c *echo.Context) error {
		uid, ok := c.Get("user_id").(int64)
		if !ok {
			return echo.NewHTTPError(401, "login_required")
		}
		role := c.Get("role")
		manager := role == "admin" || role == "hrd"
		if managerOnly && !manager {
			return echo.NewHTTPError(403, "manager_required")
		}
		result, err := fn(request{c, c.Request().Context(), uid, manager, a.v})
		if errors.Is(err, pgx.ErrNoRows) {
			return echo.NewHTTPError(409, "record_missing_or_invalid_state")
		}
		var dbErr *pgconn.PgError
		if errors.As(err, &dbErr) && dbErr.Code == "23505" {
			return echo.NewHTTPError(409, "duplicate_record")
		}
		if err != nil {
			return err
		}
		return c.JSON(status, result)
	}
}

func Seed(ctx context.Context, tx pgx.Tx) error {
	q := store.New(tx)
	if err := q.SeedOffice(ctx); err != nil {
		return err
	}
	return q.SeedTypes(ctx)
}

func Register(g *echo.Group, pool *pgxpool.Pool, v *validator.Validate) {
	a := api{store.New(pool), pool, v}
	a.holidayRoutes(g)
	a.dashboardRoutes(g)
	g.GET("/office", a.handler(func(r request) (any, error) { return officeResponse(a.q.Office(r.ctx)) }, 200, false))
	g.PUT("/office", a.handler(a.office, 200, true))
	g.GET("/absence-types", a.handler(func(r request) (any, error) { return a.q.Types(r.ctx, r.manager) }, 200, false))
	g.POST("/absence-types", a.handler(a.createType, 201, true))
	g.PUT("/absence-types/:id", a.handler(a.updateType, 200, true))
	g.POST("/attendance/check-in", a.handler(a.checkIn, 201, false))
	g.POST("/attendance/check-out", a.handler(a.checkOut, 200, false))
	g.GET("/attendance", a.handler(func(r request) (any, error) { return a.q.History(r.ctx, r.user) }, 200, false))
	g.POST("/submissions", a.handler(a.submit, 201, false))
	g.GET("/submissions", a.handler(func(r request) (any, error) {
		return a.q.Requests(r.ctx, store.RequestsParams{UserID: r.user, AllUsers: r.manager})
	}, 200, false))
	g.POST("/submissions/:id/decision", a.handler(a.decide, 200, false))
	g.GET("/submissions/:id/approvals", a.handler(a.approvals, 200, false))
	g.GET("/approvals", a.handler(func(r request) (any, error) {
		return a.q.PendingApprovals(r.ctx, store.PendingApprovalsParams{Uid: r.user, Manager: r.manager})
	}, 200, false))
	g.GET("/approvals/decided", a.handler(func(r request) (any, error) {
		return a.q.DecidedApprovals(r.ctx, pgtype.Int8{Int64: r.user, Valid: true})
	}, 200, false))
	g.GET("/team", a.handler(func(r request) (any, error) {
		return a.q.Team(r.ctx, pgtype.Int8{Int64: r.user, Valid: true})
	}, 200, false))
	g.POST("/overtime/start", a.handler(a.startOvertime, 200, false))
	g.POST("/overtime/:id/end", a.handler(func(r request) (any, error) {
		id, e := r.id()
		if e != nil {
			return nil, e
		}
		return a.q.EndOvertime(r.ctx, store.EndOvertimeParams{ID: id, UserID: r.user})
	}, 200, false))
	g.GET("/leave-balance", a.handler(func(r request) (any, error) {
		year := time.Now().UTC().Add(7 * time.Hour).Year()
		balance, e := a.q.Balance(r.ctx, store.BalanceParams{UserID: r.user, Year: int32(year)})
		return map[string]any{"year": year, "remaining": balance}, e
	}, 200, false))
}

func (a api) office(r request) (any, error) {
	var input store.SetOfficeParams
	if err := r.body(&input); err != nil {
		return nil, err
	}
	s, e := time.Parse("15:04", input.Starts)
	end, e2 := time.Parse("15:04", input.Ends)
	if e != nil || e2 != nil || !end.After(s) || input.Name == "" || input.RadiusM <= 0 || input.CutoffDay < 1 || input.CutoffDay > 31 || input.AnnualLeave < 0 || input.Latitude < -90 || input.Latitude > 90 || input.Longitude < -180 || input.Longitude > 180 {
		return nil, echo.NewHTTPError(422, "invalid_office")
	}
	return officeResponse(a.q.SetOffice(r.ctx, input))
}

// Keep the office representation usable as the next PUT body.
func officeResponse(o store.OfficeConfig, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	format := func(us int64) string { return time.UnixMicro(us).UTC().Format("15:04") }
	return store.SetOfficeParams{Name: o.Name, Latitude: o.Latitude, Longitude: o.Longitude, RadiusM: o.RadiusM, AnnualLeave: o.AnnualLeave, CutoffDay: o.CutoffDay, Starts: format(o.StartTime.Microseconds), Ends: format(o.EndTime.Microseconds)}, nil
}
func (a api) createType(r request) (any, error) {
	var in store.CreateTypeParams
	if e := r.body(&in); e != nil {
		return nil, e
	}
	if in.Name == "" {
		return nil, echo.NewHTTPError(422, "name_required")
	}
	return a.q.CreateType(r.ctx, in)
}
func (a api) updateType(r request) (any, error) {
	var in store.UpdateTypeParams
	if e := r.body(&in); e != nil {
		return nil, e
	}
	if in.Name == "" {
		return nil, echo.NewHTTPError(422, "name_required")
	}
	id, e := r.id()
	if e != nil {
		return nil, e
	}
	in.ID = id
	return a.q.UpdateType(r.ctx, in)
}
