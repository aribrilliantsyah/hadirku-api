package main

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestPublicAPIReference(t *testing.T) {
	api := router(config{}, nil)
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		res := httptest.NewRecorder()
		api.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != 200 {
			t.Fatalf("GET %s returned %d", path, res.Code)
		}
		return res
	}
	page := get("/docs").Body.String()
	if !strings.Contains(page, "createApiReference") || !strings.Contains(page, "/openapi.json") {
		t.Fatal("Scalar must load the published API contract")
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(get("/openapi.json").Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`:(\w+)`)
	for _, route := range api.Router().Routes() {
		if route.Method == echo.RouteNotFound {
			continue
		}
		if !strings.HasPrefix(route.Path, "/api/v2/") && route.Path != "/healthz" {
			continue
		}
		path := param.ReplaceAllString(route.Path, "{$1}")
		method := strings.ToLower(route.Method)
		if _, ok := spec.Paths[path][method]; !ok {
			t.Errorf("undocumented route %s %s", route.Method, path)
		}
		delete(spec.Paths[path], method)
	}
	for path, methods := range spec.Paths {
		for method := range methods {
			t.Errorf("documented route missing from server: %s %s", method, path)
		}
	}
}
