package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"

	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
)

type pingerFunc func(ctx context.Context) error

func (f pingerFunc) PingContext(ctx context.Context) error { return f(ctx) }

var (
	up     = pingerFunc(func(context.Context) error { return nil })
	down   = pingerFunc(func(context.Context) error { return errors.New("dial db.internal: secret") })
	broken = pingerFunc(func(context.Context) error { panic("secret") })
)

func contract(t *testing.T) libopenapi.Document {
	t.Helper()
	spec, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	document, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func request(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("X-Request-ID", "chosen-by-client")
	return r
}

// serve returns the response and everything that was logged.
func serve(database httpapi.Pinger, r *http.Request) (*httptest.ResponseRecorder, string) {
	var logged bytes.Buffer
	w := httptest.NewRecorder()
	router, err := httpapi.NewAPIRouter(httpapi.API{Base: httpapi.Base{Database: database, Log: slog.New(slog.NewJSONHandler(&logged, nil))}})
	if err != nil {
		panic(err)
	}
	router.ServeHTTP(w, r)
	return w, logged.String()
}

func TestContractIsValid(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if ok, problems := v.ValidateDocument(); !ok {
		for _, p := range problems {
			t.Errorf("%s: %s", p.Message, p.Reason)
		}
	}
}

func TestResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for name, tt := range map[string]struct {
		path     string
		database httpapi.Pinger
		status   int
	}{
		"alive":                   {"/healthz", up, http.StatusOK},
		"alive without database":  {"/healthz", down, http.StatusOK},
		"ready":                   {"/readyz", up, http.StatusOK},
		"database down":           {"/readyz", down, http.StatusServiceUnavailable},
		"panic becomes a problem": {"/readyz", broken, http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			r := request(http.MethodGet, "http://localhost:8080"+tt.path)
			w, _ := serve(tt.database, r)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
			if strings.Contains(w.Body.String(), "secret") {
				t.Errorf("response leaks the cause: %s", w.Body)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestRoutesMatchTheContract(t *testing.T) {
	model, err := contract(t).BuildV3Model()
	if err != nil {
		t.Fatal(err)
	}
	var documented, served []string
	for path, item := range model.Model.Paths.PathItems.FromOldest() {
		for method := range item.GetOperations().FromOldest() {
			documented = append(documented, strings.ToUpper(method)+" "+path)
		}
	}
	parameter := regexp.MustCompile(`:(\w+)`)
	for _, router := range []*gin.Engine{newFakes().api(t), newFakes().admin(t)} {
		for _, route := range router.Routes() {
			served = append(served, route.Method+" "+parameter.ReplaceAllString(route.Path, "{$1}"))
		}
	}
	slices.Sort(documented)
	slices.Sort(served)
	served = slices.Compact(served) // both processes serve the probes
	if !slices.Equal(documented, served) {
		t.Errorf("documented routes = %v, served routes = %v", documented, served)
	}
}

func TestUnknownRequestsGetAProblem(t *testing.T) {
	for name, tt := range map[string]struct {
		method, path, code string
		status             int
	}{
		"path":   {http.MethodGet, "/nope", "NOT_FOUND", http.StatusNotFound},
		"method": {http.MethodPost, "/healthz", "METHOD_NOT_ALLOWED", http.StatusMethodNotAllowed},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := serve(up, request(tt.method, tt.path))
			var body struct {
				Status    int    `json:"status"`
				Code      string `json:"code"`
				RequestID string `json:"request_id"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q: %v", w.Body, err)
			}
			if w.Code != tt.status || body.Status != tt.status || body.Code != tt.code {
				t.Errorf("status = %d, body = %+v", w.Code, body)
			}
			if got := w.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q", got)
			}
			if _, err := uuid.Parse(body.RequestID); err != nil || body.RequestID != w.Header().Get("X-Request-ID") {
				t.Errorf("request ID: body %q, header %q", body.RequestID, w.Header().Get("X-Request-ID"))
			}
		})
	}
}

func TestResponsesCarrySafeHeaders(t *testing.T) {
	w, _ := serve(up, request(http.MethodGet, "/healthz"))
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
	} {
		if got := w.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestReadinessCheckHasADeadline(t *testing.T) {
	var limited bool
	serve(pingerFunc(func(ctx context.Context) error {
		_, limited = ctx.Deadline()
		return nil
	}), request(http.MethodGet, "/readyz"))
	if !limited {
		t.Error("the database check can hang forever")
	}
}

func TestRequestLog(t *testing.T) {
	w, logged := serve(down, request(http.MethodGet, "/readyz?token=private"))
	for _, want := range []string{`"status":503`, `"path":"/readyz"`, w.Header().Get("X-Request-ID"), "dial db.internal"} {
		if want == "" || !strings.Contains(logged, want) {
			t.Errorf("log lacks %q: %s", want, logged)
		}
	}
	if strings.Contains(logged, "private") {
		t.Errorf("log contains the query string: %s", logged)
	}
}

func TestServerLimitsSlowClients(t *testing.T) {
	s := httpapi.NewServer(":0", http.NotFoundHandler())
	if s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 || s.MaxHeaderBytes == 0 {
		t.Errorf("server has unlimited timeouts: %+v", s)
	}
}
