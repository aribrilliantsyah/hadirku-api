package attendance

import (
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
	"time"
)

func (a api) holidayRoutes(g *echo.Group) {
	g.GET("/holidays", a.handler(func(r request) (any, error) { return a.q.Holidays(r.ctx) }, 200, false))
	g.PUT("/holidays/:date", a.handler(func(r request) (any, error) {
		day := r.Param("date")
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return nil, echo.NewHTTPError(422, "invalid_date")
		}
		var in struct {
			Name string `json:"name" validate:"required,max=200"`
		}
		if err := r.body(&in); err != nil {
			return nil, err
		}
		return a.q.SetHoliday(r.ctx, store.SetHolidayParams{Day: day, Name: in.Name})
	}, 200, true))
	g.DELETE("/holidays/:date", a.handler(func(r request) (any, error) {
		day := r.Param("date")
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return nil, echo.NewHTTPError(422, "invalid_date")
		}
		count, err := a.q.DeleteHoliday(r.ctx, day)
		if err == nil && count == 0 {
			return nil, echo.NewHTTPError(404, "holiday_missing")
		}
		return map[string]string{"deleted": day}, err
	}, 200, true))
}
