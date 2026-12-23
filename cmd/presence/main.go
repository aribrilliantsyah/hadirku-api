package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"presence/internal/account"
	"presence/internal/apidocs"
	"presence/internal/attendance"
	"presence/internal/report"
	"presence/migrations"
)

// version is set at build time with -ldflags "-X main.version=v0.0.1".
var version = "dev"

type config struct {
	WebOrigins  []string `env:"WEB_ORIGINS"`
	DatabaseURL string   `env:"DATABASE_URL,required,notEmpty"`
	Address     string   `env:"LISTEN_ADDR" envDefault:"127.0.0.1:8080"`
	UploadDir   string   `env:"UPLOAD_DIR,notEmpty" envDefault:"./uploads"`
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	if len(args) != 1 {
		return errors.New("usage: presence [serve|migrate|seed|version]")
	}
	if args[0] == "version" {
		fmt.Println(version)
		return nil
	}
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	defer pool.Close()
	if err = pool.Ping(ctx); err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	switch args[0] {
	case "migrate":
		return migrate(ctx, pool)
	case "seed":
		return seed(ctx, pool)
	case "serve":
		if err := migrate(ctx, pool); err != nil {
			return fmt.Errorf("startup migration: %w", err)
		}
		if err := seed(ctx, pool); err != nil {
			return fmt.Errorf("startup seed: %w", err)
		}
		return serve(ctx, cfg, pool)
	default:
		return errors.New("usage: presence [serve|migrate|seed|version]")
	}
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func seed(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := account.Seed(ctx, tx); err != nil {
			return err
		}
		return attendance.Seed(ctx, tx)
	})
}

func router(cfg config, pool *pgxpool.Pool) *echo.Echo {
	e := echo.New()
	e.Logger = slog.Default()
	if len(cfg.WebOrigins) > 0 {
		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{AllowOrigins: cfg.WebOrigins, AllowHeaders: []string{"Authorization", "Content-Type"}}))
	}
	e.Use(middleware.Recover(), middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogMethod: true, LogRoutePath: true, LogStatus: true, LogLatency: true, HandleError: true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			slog.InfoContext(c.Request().Context(), "http", "method", v.Method, "route", v.RoutePath, "status", v.Status, "duration", v.Latency)
			return nil
		},
	}))
	e.GET("/healthz", func(c *echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), time.Second)
		defer cancel()
		if pool.Ping(ctx) != nil {
			return c.NoContent(http.StatusServiceUnavailable)
		}
		return c.NoContent(http.StatusOK)
	})
	apidocs.Register(e)
	public := e.Group("/api/v2")
	private := e.Group("/api/v2", account.Auth(pool))
	v := validator.New(validator.WithRequiredStructEnabled())
	account.Register(public, private, pool, v)
	attendance.Register(private, pool, v)
	report.Register(private, pool, v, cfg.UploadDir)
	return e
}

func serve(ctx context.Context, cfg config, pool *pgxpool.Pool) error {
	if err := os.MkdirAll(cfg.UploadDir, 0700); err != nil {
		return fmt.Errorf("upload directory: %w", err)
	}
	e := router(cfg, pool)
	server := echo.StartConfig{Address: cfg.Address, HideBanner: true, HidePort: true, BeforeServeFunc: func(s *http.Server) error {
		s.ReadHeaderTimeout = 5 * time.Second
		s.ReadTimeout = time.Minute
		s.WriteTimeout = 2 * time.Minute
		s.IdleTimeout = time.Minute
		return nil
	}}
	slog.Info("starting Hadirku", "address", cfg.Address)
	return server.Start(ctx, e)
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		slog.Error("Hadirku failed", "error", err)
		os.Exit(1)
	}
}
