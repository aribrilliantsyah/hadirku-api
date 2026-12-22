// Package listing reads the query parameters every list endpoint shares and
// shapes the paged response.
//
// Lists take limit (1-100, default 20), offset, q (case-insensitive substring)
// and sort (one of the keys the endpoint allows; the first is the default), and
// answer {"items": [...], "total": n} where total counts every row that matches
// the filters, not only the returned page.
package listing

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
	maxQuery     = 100
)

type Page[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

type Params struct {
	Limit  int32
	Offset int32
	Sort   string
	// Q is a ready ILIKE pattern, or NULL when the person did not search.
	Q pgtype.Text
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func Parse(c *echo.Context, sorts ...string) (Params, error) {
	p := Params{Limit: DefaultLimit, Sort: sorts[0]}
	if v := c.QueryParam("limit"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 || n > MaxLimit {
			return p, echo.NewHTTPError(422, "invalid_limit")
		}
		p.Limit = int32(n)
	}
	if v := c.QueryParam("offset"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 0 {
			return p, echo.NewHTTPError(422, "invalid_offset")
		}
		p.Offset = int32(n)
	}
	if v := c.QueryParam("sort"); v != "" {
		if !slices.Contains(sorts, v) {
			return p, echo.NewHTTPError(422, "invalid_sort")
		}
		p.Sort = v
	}
	q := strings.TrimSpace(c.QueryParam("q"))
	if len([]rune(q)) > maxQuery {
		return p, echo.NewHTTPError(422, "invalid_query")
	}
	if q != "" {
		p.Q = pgtype.Text{String: "%" + likeEscaper.Replace(q) + "%", Valid: true}
	}
	return p, nil
}

// Enum returns the parameter when it is one of allowed, "" when it is absent.
func Enum(c *echo.Context, name string, allowed ...string) (string, error) {
	v := c.QueryParam(name)
	if v != "" && !slices.Contains(allowed, v) {
		return "", echo.NewHTTPError(422, "invalid_"+name)
	}
	return v, nil
}

func Text(v string) pgtype.Text { return pgtype.Text{String: v, Valid: v != ""} }

func Bool(c *echo.Context, name string) (pgtype.Bool, error) {
	switch c.QueryParam(name) {
	case "":
		return pgtype.Bool{}, nil
	case "true":
		return pgtype.Bool{Bool: true, Valid: true}, nil
	case "false":
		return pgtype.Bool{Valid: true}, nil
	}
	return pgtype.Bool{}, echo.NewHTTPError(422, "invalid_"+name)
}

// ID reads a non-negative identifier filter; 0 is a real value for some lists
// (for example "no supervisor").
func ID(c *echo.Context, name string) (pgtype.Int8, error) {
	v := c.QueryParam(name)
	if v == "" {
		return pgtype.Int8{}, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return pgtype.Int8{}, echo.NewHTTPError(422, "invalid_"+name)
	}
	return pgtype.Int8{Int64: n, Valid: true}, nil
}

func Date(c *echo.Context, name string) (pgtype.Date, error) {
	v := c.QueryParam(name)
	if v == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return pgtype.Date{}, echo.NewHTTPError(422, "invalid_"+name)
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}
