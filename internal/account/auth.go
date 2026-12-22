package account

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
	db "presence/internal/account/accountdb"
)

type service struct {
	pool *pgxpool.Pool
	v    *validator.Validate
	q    *db.Queries
}

func Register(public, private *echo.Group, pool *pgxpool.Pool, v *validator.Validate) {
	s := service{pool, v, db.New(pool)}
	public.POST("/auth/login", s.login)
	public.POST("/auth/recovery", s.recovery)
	public.POST("/auth/recovery/confirm", s.confirm)
	private.POST("/auth/logout", s.logout)
	private.GET("/me", s.me)
	private.PUT("/me/password", s.password)
	private.GET("/users/:id", s.profile)
	admin := private.Group("/users", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Get("role") != "admin" {
				return echo.NewHTTPError(403, "admin_required")
			}
			return next(c)
		}
	})
	admin.GET("", s.list)
	admin.GET("/hierarchy", s.hierarchy)
	admin.POST("", s.create)
	admin.PUT("/:id", s.update)
	admin.DELETE("/:id/device", s.resetDevice)
	admin.PUT("/:id/password", s.password)
}

func (s service) read(c *echo.Context, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 32768))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF || s.v.Struct(v) != nil {
		return echo.NewHTTPError(422, "invalid_input")
	}
	return nil
}
func digest(token string) []byte { sum := sha256.Sum256([]byte(token)); return sum[:] }
func Auth(pool *pgxpool.Pool) echo.MiddlewareFunc {
	q := db.New(pool)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			scheme, token, ok := strings.Cut(c.Request().Header.Get("Authorization"), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) != 43 {
				return echo.NewHTTPError(401, "invalid_session")
			}
			id, err := q.Identity(c.Request().Context(), digest(token))
			if errors.Is(err, pgx.ErrNoRows) {
				return echo.NewHTTPError(401, "invalid_session")
			}
			if err != nil {
				return err
			}
			c.Set("user_id", id.ID)
			c.Set("role", id.Role)
			c.Set("token_digest", digest(token))
			return next(c)
		}
	}
}
func (s service) login(c *echo.Context) error {
	var r struct {
		Username string `json:"username" validate:"required,max=128"`
		Password string `json:"password" validate:"required,max=72"`
		Device   string `json:"device_id" validate:"max=256"`
	}
	if err := s.read(c, &r); err != nil {
		return err
	}
	ctx := c.Request().Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	user, err := q.LoginUser(ctx, r.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(401, "invalid_credentials")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(r.Password)) != nil {
		return echo.NewHTTPError(401, "invalid_credentials")
	}
	if user.DeviceRequired {
		if r.Device == "" || (user.DeviceID.Valid && user.DeviceID.String != r.Device) {
			return echo.NewHTTPError(403, "device_mismatch")
		}
		if err = q.BindDevice(ctx, db.BindDeviceParams{ID: user.ID, Device: r.Device}); err != nil {
			return writeError(err)
		}
	}
	token := randomToken()
	if err = q.DeleteExpired(ctx); err != nil {
		return err
	}
	if err = q.NewSession(ctx, db.NewSessionParams{Digest: digest(token), UserID: user.ID}); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(200, map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": 43200})
}
func (s service) logout(c *echo.Context) error {
	if err := s.q.Logout(c.Request().Context(), c.Get("token_digest").([]byte)); err != nil {
		return err
	}
	return c.NoContent(204)
}
func writeError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return echo.NewHTTPError(409, "already_exists")
	}
	return err
}
func paramID(c *echo.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, echo.NewHTTPError(400, "invalid_id")
	}
	return id, nil
}
