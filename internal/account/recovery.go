package account

import (
	"crypto/tls"
	"errors"
	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"net"
	"net/mail"
	"net/smtp"
	db "presence/internal/account/accountdb"
	"time"
)

type mailConfig struct {
	Address  string `env:"SMTP_ADDRESS,required,notEmpty"`
	From     string `env:"SMTP_FROM,required,notEmpty"`
	Username string `env:"SMTP_USERNAME"`
	Password string `env:"SMTP_PASSWORD"`
}

func sendReset(cfg mailConfig, email, token string) error {
	host, _, err := net.SplitHostPort(cfg.Address)
	if err != nil {
		return err
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return err
	}
	recipient, err := mail.ParseAddress(email)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp", cfg.Address, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	smtpClient, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer smtpClient.Close()
	if err = smtpClient.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if cfg.Username != "" {
		if err = smtpClient.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, host)); err != nil {
			return err
		}
	}
	if err = smtpClient.Mail(from.Address); err != nil {
		return err
	}
	if err = smtpClient.Rcpt(recipient.Address); err != nil {
		return err
	}
	w, err := smtpClient.Data()
	if err != nil {
		return err
	}
	_, err = w.Write([]byte("From: " + from.String() + "\r\nTo: " + recipient.String() + "\r\nSubject: Pemulihan akun presensi\r\n\r\nToken (15 menit): " + token + "\r\n"))
	if err != nil {
		return err
	}
	return w.Close()
}
func (s service) recovery(c *echo.Context) error {
	var r struct {
		Email string `json:"email" validate:"required,email,max=254"`
	}
	if err := s.read(c, &r); err != nil {
		return err
	}
	var cfg mailConfig
	if env.Parse(&cfg) != nil {
		return echo.NewHTTPError(503, "mail_unavailable")
	}
	ctx := c.Request().Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	u, err := q.ResetRecipient(ctx, r.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.NoContent(202)
	}
	if err != nil {
		return err
	}
	token := randomToken()
	n, err := q.IssueReset(ctx, db.IssueResetParams{UserID: u.ID, Digest: digest(token)})
	if err != nil {
		return err
	}
	if n > 0 {
		if err = sendReset(cfg, u.Email, token); err != nil {
			return echo.NewHTTPError(503, "mail_unavailable")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return c.NoContent(202)
}
func (s service) confirm(c *echo.Context) error {
	var r struct {
		Token string `json:"token" validate:"required,len=43"`
		New   string `json:"new_password" validate:"required,min=12,max=72"`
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
	d := digest(r.Token)
	id, err := q.FindReset(ctx, d)
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(400, "invalid_reset_token")
	}
	if err != nil {
		return err
	}
	if _, err = q.LockHash(ctx, id); err != nil {
		return err
	}
	n, err := q.ConsumeReset(ctx, d)
	if err != nil {
		return err
	}
	if n == 0 {
		return echo.NewHTTPError(400, "invalid_reset_token")
	}
	h, err := passwordHash(r.New)
	if err != nil {
		return err
	}
	if _, err = q.ChangePassword(ctx, db.ChangePasswordParams{ID: id, PasswordHash: h}); err != nil {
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
