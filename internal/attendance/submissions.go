package attendance

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"presence/internal/attendance/store"
)

// Leave and sick days are requested by the employee. Overtime for someone with a
// supervisor is requested by the direct supervisor; a supervisor or a person without
// one requests their own. Every request then climbs the chain of active supervisors
// above the person (the submitter's own level counts as approved). HRD gives the last
// approval; when the top of the chain is HRD or admin, that supervisor's approval is it.
func (a api) submit(r request) (any, error) {
	var in struct {
		Kind       string `json:"kind" validate:"oneof=absence overtime"`
		Date       string `json:"work_date" validate:"required,datetime=2006-01-02"`
		Reason     string `json:"reason" validate:"required,max=2000"`
		Attachment string `json:"attachment" validate:"max=512"`
		TypeID     int64  `json:"absence_type_id" validate:"gte=0"`
		UserID     int64  `json:"user_id" validate:"gte=0"`
	}
	if e := r.body(&in); e != nil {
		return nil, e
	}
	if (in.Kind == "absence") != (in.TypeID > 0) {
		return nil, echo.NewHTTPError(422, "invalid_absence_type")
	}
	subject := r.user
	if in.UserID > 0 {
		subject = in.UserID
	}
	if in.Kind == "absence" && subject != r.user {
		return nil, echo.NewHTTPError(403, "absence_is_self_service")
	}
	var result store.Submission
	err := pgx.BeginFunc(r.ctx, a.pool, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		if _, e := q.LockUser(r.ctx, subject); e != nil {
			return e
		}
		boss, e := q.Supervisor(r.ctx, subject)
		if e != nil {
			return e
		}
		if in.Kind == "overtime" {
			if subject == r.user {
				leads, e := q.HasReports(r.ctx, pgtype.Int8{Int64: r.user, Valid: true})
				if e != nil {
					return e
				}
				if boss.Valid && !leads {
					return echo.NewHTTPError(403, "overtime_requested_by_supervisor")
				}
			} else if !boss.Valid || boss.Int64 != r.user {
				return echo.NewHTTPError(403, "direct_supervisor_required")
			}
		}
		chain, e := q.SupervisorChain(r.ctx, subject)
		if e != nil {
			return e
		}
		if result, e = q.Submit(r.ctx, store.SubmitParams{Uid: subject, Submitter: r.user, Kind: in.Kind, Day: in.Date, Reason: in.Reason, Attachment: in.Attachment, TypeID: in.TypeID}); e != nil {
			return e
		}
		step := int16(0)
		for _, approver := range chain {
			if approver.ID == r.user {
				continue
			}
			step++
			if e = q.AddApproval(r.ctx, store.AddApprovalParams{SubmissionID: result.ID, Step: step, Stage: "supervisor", ApproverID: pgtype.Int8{Int64: approver.ID, Valid: true}}); e != nil {
				return e
			}
		}
		if top := len(chain) - 1; top >= 0 && isManager(chain[top].Role) {
			if step > 0 {
				return nil
			}
			// The top HRD or admin requested it for their own report: nothing is left to approve.
			result, e = q.Decide(r.ctx, store.DecideParams{ID: result.ID, Status: "approved", Actor: r.user})
			return e
		}
		return q.AddApproval(r.ctx, store.AddApprovalParams{SubmissionID: result.ID, Step: step + 1, Stage: "hrd"})
	})
	return result, err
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
			if s.UserID != r.user && s.SubmittedBy != r.user {
				return echo.NewHTTPError(403, "owner_required")
			}
			result, e = q.Decide(r.ctx, store.DecideParams{ID: id, Status: in.Status, Actor: r.user})
			return e
		}
		step, e := q.CurrentApproval(r.ctx, id)
		if e != nil {
			return e
		}
		if step.Stage == "supervisor" {
			if step.ApproverID.Int64 != r.user {
				return echo.NewHTTPError(403, "awaiting_supervisor")
			}
		} else {
			// The HRD stage belongs to HRD or admin at the top of the hierarchy, who may
			// also approve their own requests.
			if !r.manager {
				return echo.NewHTTPError(403, "awaiting_hrd")
			}
			boss, e := q.Supervisor(r.ctx, r.user)
			if e != nil {
				return e
			}
			if boss.Valid {
				return echo.NewHTTPError(403, "top_hrd_required")
			}
		}
		steps, e := q.Approvals(r.ctx, id)
		if e != nil {
			return e
		}
		final := in.Status == "rejected" || steps[len(steps)-1].Step == step.Step
		if final && in.Status == "approved" && s.Kind == "absence" {
			if _, e = q.LockUser(r.ctx, s.UserID); e != nil {
				return e
			}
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
		if e = q.DecideApproval(r.ctx, store.DecideApprovalParams{SubmissionID: id, Step: step.Step, Status: in.Status, Actor: r.user}); e != nil {
			return e
		}
		if !final {
			result = s
			return nil
		}
		result, e = q.Decide(r.ctx, store.DecideParams{ID: id, Status: in.Status, Actor: r.user})
		return e
	})
	return result, err
}

func isManager(role string) bool { return role == "admin" || role == "hrd" }

func (a api) startOvertime(r request) (any, error) {
	return a.q.StartOvertime(r.ctx, r.user)
}

// Approvals is visible to the person, the submitter, anyone in the approval steps, and managers.
func (a api) approvals(r request) (any, error) {
	id, e := r.id()
	if e != nil {
		return nil, e
	}
	s, e := a.q.GetSubmission(r.ctx, id)
	if e != nil {
		return nil, e
	}
	steps, e := a.q.ApprovalSteps(r.ctx, id)
	if e != nil {
		return nil, e
	}
	allowed := r.manager || s.UserID == r.user || s.SubmittedBy == r.user
	for _, step := range steps {
		allowed = allowed || step.ApproverID.Int64 == r.user
	}
	if !allowed {
		return nil, echo.NewHTTPError(403, "forbidden")
	}
	return steps, nil
}
