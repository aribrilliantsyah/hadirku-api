package attendance

import (
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"math"
	"presence/internal/attendance/store"
)

type location struct {
	Latitude  *float64 `json:"latitude" validate:"required,gte=-90,lte=90"`
	Longitude *float64 `json:"longitude" validate:"required,gte=-180,lte=180"`
}

func distance(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	h := math.Pow(math.Sin((lat1-lat2)*rad/2), 2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lon1-lon2)*rad/2), 2)
	return 12742000 * math.Asin(math.Sqrt(math.Min(1, h)))
}
func (p location) allowed(r request, q *store.Queries, mode string, wfh bool) error {
	if mode == "wfh" {
		if wfh {
			return nil
		}
		return echo.NewHTTPError(403, "wfh_disabled")
	}
	office, e := q.Office(r.ctx)
	if e != nil {
		return e
	}
	if distance(*p.Latitude, *p.Longitude, office.Latitude, office.Longitude) > float64(office.RadiusM) {
		return echo.NewHTTPError(422, "outside_office_radius")
	}
	return nil
}
func (a api) checkIn(r request) (any, error) {
	var in struct {
		location
		Mode string `json:"mode" validate:"oneof=wfo wfh"`
	}
	if e := r.body(&in); e != nil {
		return nil, e
	}
	var entry store.Attendance
	err := pgx.BeginFunc(r.ctx, a.pool, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		wfh, e := q.LockUser(r.ctx, r.user)
		if e != nil {
			return e
		}
		if e = in.allowed(r, q, in.Mode, wfh); e != nil {
			return e
		}
		entry, e = q.CheckIn(r.ctx, store.CheckInParams{UserID: r.user, Mode: in.Mode, Latitude: *in.Latitude, Longitude: *in.Longitude})
		return e
	})
	return entry, err
}
func (a api) checkOut(r request) (any, error) {
	var in location
	if e := r.body(&in); e != nil {
		return nil, e
	}
	entry, e := a.q.Today(r.ctx, r.user)
	if e != nil {
		return nil, e
	}
	if e = in.allowed(r, a.q, entry.Mode, true); e != nil {
		return nil, e
	}
	return a.q.CheckOut(r.ctx, store.CheckOutParams{UserID: r.user, Lat: *in.Latitude, Lon: *in.Longitude})
}
