package attendance

import (
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
)

func (a api) submit(r request) (any, error) {
	var in struct {
		Kind       string `json:"kind" validate:"oneof=absence overtime"`
		Date       string `json:"work_date" validate:"required,datetime=2006-01-02"`
		Reason     string `json:"reason" validate:"required,max=2000"`
		Attachment string `json:"attachment" validate:"max=512"`
		TypeID     int64  `json:"absence_type_id" validate:"gte=0"`
	}
	if e := r.body(&in); e != nil {
		return nil, e
	}
	if (in.Kind == "absence") != (in.TypeID > 0) {
		return nil, echo.NewHTTPError(422, "invalid_absence_type")
	}
	return a.q.Submit(r.ctx, store.SubmitParams{Uid: r.user, Kind: in.Kind, Day: in.Date, Reason: in.Reason, Attachment: in.Attachment, TypeID: in.TypeID})
}
func (a api) decide(r request) (any, error) {
	id, e := r.id()
	if e != nil {
		return nil, e
	}
	var in struct {
		Status string `json:"status" validate:"oneof=approved rejected cancelled"`
	}
	if e = r.body(&in); e != nil {
		return nil, e
	}
	var result store.Submission
	err := pgx.BeginFunc(r.ctx, a.pool, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		s, e := q.GetRequest(r.ctx, id)
		if e != nil {
			return e
		}
		if in.Status == "cancelled" {
			if s.UserID != r.user {
				return echo.NewHTTPError(403, "owner_required")
			}
		} else if !r.manager || s.UserID == r.user {
			return echo.NewHTTPError(403, "independent_manager_required")
		}
		if _, e = q.LockUser(r.ctx, s.UserID); e != nil {
			return e
		}
		if in.Status == "approved" && s.Kind == "absence" {
			present, e := q.HasAttendance(r.ctx, store.HasAttendanceParams{UserID: s.UserID, WorkDate: s.WorkDate})
			if e != nil {
				return e
			}
			if present {
				return echo.NewHTTPError(409, "attendance_exists")
			}
			if s.CutLeave {
				balance, e := q.Balance(r.ctx, store.BalanceParams{UserID: s.UserID, Year: int32(s.WorkDate.Time.Year())})
				if e != nil {
					return e
				}
				if balance < 1 {
					return echo.NewHTTPError(409, "leave_exhausted")
				}
			}
		}
		result, e = q.Decide(r.ctx, store.DecideParams{ID: id, Status: in.Status, Actor: r.user})
		return e
	})
	return result, err
}
func (a api) startOvertime(r request) (any, error) {
	return a.q.StartOvertime(r.ctx, r.user)
}
