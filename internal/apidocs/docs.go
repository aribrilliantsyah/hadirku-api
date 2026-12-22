// Package apidocs serves the API contract and its interactive reference.
package apidocs

import (
	_ "embed"
	"net/http"

	"github.com/labstack/echo/v5"
)

//go:embed openapi.json
var spec []byte

//go:embed index.html
var page string

//go:embed favicon.ico
var favicon []byte

func Register(e *echo.Echo) {
	e.GET("/favicon.ico", func(c *echo.Context) error {
		return c.Blob(http.StatusOK, "image/x-icon", favicon)
	})
	e.GET("/openapi.json", func(c *echo.Context) error {
		return c.Blob(http.StatusOK, "application/json", spec)
	})
	e.GET("/docs", func(c *echo.Context) error {
		return c.HTML(http.StatusOK, page)
	})
	e.GET("/docs/", func(c *echo.Context) error {
		return c.Redirect(http.StatusPermanentRedirect, "/docs")
	})
}
