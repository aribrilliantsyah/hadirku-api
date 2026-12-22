package account

import (
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
	db "presence/internal/account/accountdb"
	"presence/internal/listing"
)

type userFields struct {
	UserCode       string `json:"user_code" validate:"max=64"`
	Phone          string `json:"phone" validate:"max=64"`
	Address        string `json:"address" validate:"max=1024"`
	Description    string `json:"description" validate:"max=2048"`
	StartedWorkAt  string `json:"started_work_at" validate:"omitempty,datetime=2006-01-02"`
	ProfilePicture string `json:"profile_picture" validate:"omitempty,len=32,hexadecimal"`
	Name           string `json:"name" validate:"required,max=200"`
	Role           string `json:"role" validate:"required,oneof=admin hrd karyawan"`
	Email          string `json:"email" validate:"required,email,max=254"`
	CanWFH         bool   `json:"can_wfh"`
	DeviceRequired bool   `json:"device_required"`
	SupervisorID   int64  `json:"supervisor_id" validate:"gte=0"`
}

func nullableText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}
func (s service) supervisor(c *echo.Context, user int64, r userFields) (pgtype.Int8, error) {
	if r.SupervisorID == 0 {
		return pgtype.Int8{}, nil
	}
	ok, err := s.q.SupervisorAllowed(c.Request().Context(), db.SupervisorAllowedParams{UserID: user, Supervisor: r.SupervisorID})
	if err != nil {
		return pgtype.Int8{}, err
	}
	if !ok.Bool {
		return pgtype.Int8{}, echo.NewHTTPError(422, "invalid_supervisor")
	}
	return pgtype.Int8{Int64: r.SupervisorID, Valid: true}, nil
}
func (s service) profileInputs(c *echo.Context, r userFields) (pgtype.Date, error) {
	var date pgtype.Date
	if r.StartedWorkAt != "" {
		t, err := time.Parse(time.DateOnly, r.StartedWorkAt)
		if err != nil {
			return date, echo.NewHTTPError(422, "invalid_started_work_at")
		}
		date = pgtype.Date{Time: t, Valid: true}
	}
	if r.ProfilePicture != "" {
		ok, err := s.q.IsProfileImage(c.Request().Context(), r.ProfilePicture)
		if err != nil {
			return date, err
		}
		if !ok {
			return date, echo.NewHTTPError(422, "invalid_profile_picture")
		}
	}
	return date, nil
}

// Me adds the direct supervisor's name, which the person cannot read from /users/{id}.
func (s service) me(c *echo.Context) error {
	id := c.Get("user_id").(int64)
	u, err := s.q.Profile(c.Request().Context(), id)
	if err != nil {
		return err
	}
	var boss *string
	if u.SupervisorID.Valid {
		name, err := s.q.SupervisorName(c.Request().Context(), id)
		if err != nil {
			return err
		}
		boss = &name
	}
	return c.JSON(200, struct {
		db.ProfileRow
		SupervisorName *string `json:"supervisor_name"`
	}{u, boss})
}
func (s service) profile(c *echo.Context) error {
	id, err := paramID(c)
	if err != nil {
		return err
	}
	if id != c.Get("user_id") && c.Get("role") != "admin" && c.Get("role") != "hrd" {
		return echo.NewHTTPError(403, "forbidden")
	}
	return s.show(c, id)
}
func (s service) show(c *echo.Context, id int64) error {
	u, err := s.q.Profile(c.Request().Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(404, "user_not_found")
	}
	if err != nil {
		return err
	}
	return c.JSON(200, u)
}

// List pages accounts. q searches name, username, email and employee code;
// supervisor_id=0 lists people without a supervisor.
func (s service) list(c *echo.Context) error {
	p, err := listing.Parse(c, "id", "name", "newest")
	if err != nil {
		return err
	}
	role, err := listing.Enum(c, "role", "admin", "hrd", "karyawan")
	if err != nil {
		return err
	}
	active, err := listing.Bool(c, "active")
	if err != nil {
		return err
	}
	boss, err := listing.ID(c, "supervisor_id")
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	rows, err := s.q.ListUsers(ctx, db.ListUsersParams{Active: active, Role: listing.Text(role), Supervisor: boss, Q: p.Q, Sort: p.Sort, Off: p.Offset, Lim: p.Limit})
	if err != nil {
		return err
	}
	total, err := s.q.CountUsers(ctx, db.CountUsersParams{Active: active, Role: listing.Text(role), Supervisor: boss, Q: p.Q})
	if err != nil {
		return err
	}
	return c.JSON(200, listing.Page[db.ListUsersRow]{Items: rows, Total: total})
}

// Hierarchy returns every active person who has a supervisor or reports, so the
// org chart does not depend on which page of users is loaded.
func (s service) hierarchy(c *echo.Context) error {
	rows, err := s.q.Hierarchy(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(200, rows)
}
func (s service) create(c *echo.Context) error {
	var r struct {
		userFields
		Username string `json:"username" validate:"required,max=128"`
		Password string `json:"password" validate:"required,min=12,max=72"`
	}
	if err := s.read(c, &r); err != nil {
		return err
	}
	date, err := s.profileInputs(c, r.userFields)
	if err != nil {
		return err
	}
	boss, err := s.supervisor(c, 0, r.userFields)
	if err != nil {
		return err
	}
	hash, err := passwordHash(r.Password)
	if err != nil {
		return err
	}
	id, err := s.q.CreateUser(c.Request().Context(), db.CreateUserParams{Username: r.Username, Name: r.Name, Role: r.Role, Email: r.Email, PasswordHash: hash, CanWfh: r.CanWFH,
		UserCode: nullableText(r.UserCode), Phone: r.Phone, Address: r.Address, Description: r.Description, StartedWorkAt: date, ProfilePicture: nullableText(r.ProfilePicture),
		DeviceRequired: r.DeviceRequired, SupervisorID: boss})
	if err != nil {
		return writeError(err)
	}
	return c.JSON(201, map[string]int64{"id": id})
}
func passwordHash(password string) (string, error) {
	if len(password) > 72 {
		return "", echo.NewHTTPError(422, "password_too_long")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
func (s service) update(c *echo.Context) error {
	id, err := paramID(c)
	if err != nil {
		return err
	}
	var r struct {
		userFields
		Active *bool `json:"active" validate:"required"`
	}
	if err = s.read(c, &r); err != nil {
		return err
	}
	date, err := s.profileInputs(c, r.userFields)
	if err != nil {
		return err
	}
	if id == c.Get("user_id") && (!*r.Active || r.Role != "admin") {
		return echo.NewHTTPError(409, "cannot_disable_own_admin")
	}
	ctx := c.Request().Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	// Serialise hierarchy edits so two updates cannot close a cycle between them.
	if err = q.LockHierarchy(ctx); err != nil {
		return err
	}
	boss, err := service{s.pool, s.v, q}.supervisor(c, id, r.userFields)
	if err != nil {
		return err
	}
	n, err := q.UpdateUser(ctx, db.UpdateUserParams{ID: id, Name: r.Name, Email: r.Email, Role: r.Role, CanWfh: r.CanWFH,
		UserCode: nullableText(r.UserCode), Phone: r.Phone, Address: r.Address, Description: r.Description, StartedWorkAt: date, ProfilePicture: nullableText(r.ProfilePicture),
		DeviceRequired: r.DeviceRequired, Active: *r.Active, SupervisorID: boss})
	if err != nil {
		return writeError(err)
	}
	if n == 0 {
		return echo.NewHTTPError(404, "user_not_found")
	}
	if err = q.RevokeReset(ctx, id); err != nil {
		return err
	}
	if err = q.Revoke(ctx, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return c.NoContent(204)
}
func (s service) resetDevice(c *echo.Context) error {
	id, err := paramID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	n, err := q.ResetDevice(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return echo.NewHTTPError(404, "user_not_found")
	}
	if err = q.RevokeReset(ctx, id); err != nil {
		return err
	}
	if err = q.Revoke(ctx, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return c.NoContent(204)
}
func (s service) password(c *echo.Context) error {
	var r struct {
		Current string `json:"current_password"`
		New     string `json:"new_password" validate:"required,min=12,max=72"`
	}
	if err := s.read(c, &r); err != nil {
		return err
	}
	id := c.Get("user_id").(int64)
	self := c.Param("id") == ""
	var err error
	if !self {
		id, err = paramID(c)
		if err != nil {
			return err
		}
	}
	ctx := c.Request().Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	old, err := q.LockHash(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(404, "user_not_found")
	}
	if err != nil {
		return err
	}
	if self && bcrypt.CompareHashAndPassword([]byte(old), []byte(r.Current)) != nil {
		return echo.NewHTTPError(401, "invalid_credentials")
	}
	hash, err := passwordHash(r.New)
	if err != nil {
		return err
	}
	if _, err = q.ChangePassword(ctx, db.ChangePasswordParams{ID: id, PasswordHash: hash}); err != nil {
		return err
	}
	if err = q.RevokeReset(ctx, id); err != nil {
		return err
	}
	if err = q.Revoke(ctx, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return c.NoContent(204)
}
