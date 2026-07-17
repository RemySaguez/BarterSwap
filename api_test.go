package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lib/pq"
)

func TestAPICompleteWorkflow(t *testing.T) {
	handler := NewAPI(NewBarterService(newMemoryStore()))

	res := apiRequest(t, handler, http.MethodGet, "/health", "", "")
	assertStatus(t, res, http.StatusOK)
	if !strings.Contains(res.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected health response: %s", res.Body.String())
	}

	res = apiRequest(t, handler, http.MethodGet, "/docs", "", "")
	assertStatus(t, res, http.StatusOK)
	if !strings.Contains(res.Body.String(), "BarterSwap API") {
		t.Fatalf("unexpected docs response: %s", res.Body.String())
	}
	res = apiRequest(t, handler, http.MethodGet, "/openapi.yaml", "", "")
	assertStatus(t, res, http.StatusOK)
	if !strings.Contains(res.Body.String(), "openapi: 3.0.3") {
		t.Fatalf("unexpected OpenAPI response: %s", res.Body.String())
	}

	owner := apiCreateUser(t, handler, "owner")
	requester := apiCreateUser(t, handler, "requester")
	outsider := apiCreateUser(t, handler, "outsider")

	res = apiRequest(t, handler, http.MethodGet, "/api/users/1", "", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPut, "/api/users/1", "1", `{"pseudo":"owner2","bio":"bio","ville":"Lyon"}`)
	assertStatus(t, res, http.StatusOK)

	res = apiRequest(t, handler, http.MethodPut, "/api/users/1/skills", "1", `[{"nom":"Jardinage","niveau":"expert"}]`)
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodGet, "/api/users/1/skills", "", "")
	assertStatus(t, res, http.StatusOK)

	res = apiRequest(t, handler, http.MethodPost, "/api/services", "1", `{"titre":"Hedge trimming","description":"Small garden","categorie":"Jardinage","duree_minutes":60,"credits":4,"ville":"Lyon"}`)
	assertStatus(t, res, http.StatusCreated)
	var offer Service
	decodeAPIResponse(t, res, &offer)

	for _, path := range []string{
		"/api/services",
		"/api/services?categorie=Jardinage",
		"/api/services?ville=Lyon",
		"/api/services?search=garden",
	} {
		res = apiRequest(t, handler, http.MethodGet, path, "", "")
		assertStatus(t, res, http.StatusOK)
		var offers []Service
		decodeAPIResponse(t, res, &offers)
		if len(offers) != 1 {
			t.Fatalf("%s: expected one service, got %d", path, len(offers))
		}
	}
	res = apiRequest(t, handler, http.MethodGet, "/api/services/1", "", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPut, "/api/services/1", "3", `{"titre":"Forbidden update","categorie":"Jardinage","duree_minutes":60,"credits":4,"actif":true}`)
	assertStatus(t, res, http.StatusForbidden)
	res = apiRequest(t, handler, http.MethodPut, "/api/services/1", "1", `{"titre":"Careful hedge trimming","categorie":"Jardinage","duree_minutes":75,"credits":4,"ville":"Lyon","actif":true}`)
	assertStatus(t, res, http.StatusOK)

	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges", "1", `{"service_id":1}`)
	assertStatus(t, res, http.StatusBadRequest)
	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges", "2", `{"service_id":1}`)
	assertStatus(t, res, http.StatusCreated)
	var exchange Exchange
	decodeAPIResponse(t, res, &exchange)

	res = apiRequest(t, handler, http.MethodGet, "/api/exchanges?status=pending", "2", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodGet, "/api/exchanges/1", "", "")
	assertStatus(t, res, http.StatusUnauthorized)
	res = apiRequest(t, handler, http.MethodGet, "/api/exchanges/1", "3", "")
	assertStatus(t, res, http.StatusForbidden)
	res = apiRequest(t, handler, http.MethodGet, "/api/exchanges/1", "2", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPut, "/api/services/1", "1", `{"titre":"Reserved","categorie":"Jardinage","duree_minutes":60,"credits":4,"actif":true}`)
	assertStatus(t, res, http.StatusConflict)
	res = apiRequest(t, handler, http.MethodDelete, "/api/services/1", "1", "")
	assertStatus(t, res, http.StatusConflict)

	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/1/accept", "2", "")
	assertStatus(t, res, http.StatusForbidden)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/1/accept", "1", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/1/reject", "1", "")
	assertStatus(t, res, http.StatusBadRequest)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/1/complete", "3", "")
	assertStatus(t, res, http.StatusForbidden)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/1/complete", "2", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/1/complete", "2", "")
	assertStatus(t, res, http.StatusBadRequest)

	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges/1/review", "2", `{"note":6}`)
	assertStatus(t, res, http.StatusBadRequest)
	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges/1/review", "2", `{"note":5,"commentaire":"Perfect"}`)
	assertStatus(t, res, http.StatusCreated)
	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges/1/review", "1", `{"note":4}`)
	assertStatus(t, res, http.StatusCreated)
	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges/1/review", "2", `{"note":4}`)
	assertStatus(t, res, http.StatusBadRequest)
	for _, path := range []string{"/api/users/1/reviews", "/api/services/1/reviews", "/api/users/1/stats", "/api/users/2/stats"} {
		res = apiRequest(t, handler, http.MethodGet, path, "", "")
		assertStatus(t, res, http.StatusOK)
	}

	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges", "2", `{"service_id":1}`)
	assertStatus(t, res, http.StatusCreated)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/2/reject", "1", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges", "2", `{"service_id":1}`)
	assertStatus(t, res, http.StatusCreated)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/3/cancel", "2", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPost, "/api/exchanges", "2", `{"service_id":1}`)
	assertStatus(t, res, http.StatusCreated)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/4/accept", "1", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodPut, "/api/exchanges/4/cancel", "1", "")
	assertStatus(t, res, http.StatusOK)

	res = apiRequest(t, handler, http.MethodDelete, "/api/services/1", "3", "")
	assertStatus(t, res, http.StatusForbidden)
	res = apiRequest(t, handler, http.MethodDelete, "/api/services/1", "1", "")
	assertStatus(t, res, http.StatusOK)
	res = apiRequest(t, handler, http.MethodGet, "/api/services", "", "")
	assertStatus(t, res, http.StatusOK)
	var empty []Service
	decodeAPIResponse(t, res, &empty)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected an empty JSON list []: %#v", empty)
	}

	res = apiRequest(t, handler, http.MethodGet, "/api/services?categorie=Unknown", "", "")
	assertStatus(t, res, http.StatusBadRequest)
	res = apiRequest(t, handler, http.MethodGet, "/api/exchanges?status=unknown", "2", "")
	assertStatus(t, res, http.StatusBadRequest)

	if owner.ID != 1 || requester.ID != 2 || outsider.ID != 3 || offer.ID != 1 || exchange.ID != 1 {
		t.Fatalf("unexpected identifiers: owner=%d requester=%d outsider=%d service=%d exchange=%d", owner.ID, requester.ID, outsider.ID, offer.ID, exchange.ID)
	}
}

func TestAPIValidationAndRoutingTableDriven(t *testing.T) {
	handler := NewAPI(NewBarterService(newMemoryStore()))
	tests := []struct {
		name   string
		method string
		path   string
		userID string
		body   string
		want   int
		allow  string
	}{
		{name: "users method", method: http.MethodGet, path: "/api/users", want: http.StatusMethodNotAllowed, allow: "POST"},
		{name: "user method", method: http.MethodPost, path: "/api/users/1", want: http.StatusMethodNotAllowed, allow: "GET, PUT"},
		{name: "skills method", method: http.MethodPost, path: "/api/users/1/skills", want: http.StatusMethodNotAllowed},
		{name: "review list method", method: http.MethodPost, path: "/api/users/1/reviews", want: http.StatusMethodNotAllowed},
		{name: "stats method", method: http.MethodPut, path: "/api/users/1/stats", want: http.StatusMethodNotAllowed},
		{name: "service method", method: http.MethodPost, path: "/api/services/1", want: http.StatusMethodNotAllowed},
		{name: "service reviews method", method: http.MethodPost, path: "/api/services/1/reviews", want: http.StatusMethodNotAllowed},
		{name: "exchanges method", method: http.MethodDelete, path: "/api/exchanges", userID: "1", want: http.StatusMethodNotAllowed},
		{name: "exchange method", method: http.MethodPost, path: "/api/exchanges/1", want: http.StatusMethodNotAllowed},
		{name: "transition method", method: http.MethodPost, path: "/api/exchanges/1/accept", want: http.StatusMethodNotAllowed},
		{name: "review method", method: http.MethodPut, path: "/api/exchanges/1/review", want: http.StatusMethodNotAllowed},
		{name: "unknown route", method: http.MethodGet, path: "/unknown", want: http.StatusNotFound},
		{name: "unknown nested route", method: http.MethodGet, path: "/api/users/1/unknown", want: http.StatusNotFound},
		{name: "invalid path id", method: http.MethodGet, path: "/api/users/abc", want: http.StatusBadRequest},
		{name: "invalid auth id", method: http.MethodGet, path: "/api/exchanges", userID: "abc", want: http.StatusBadRequest},
		{name: "missing auth", method: http.MethodGet, path: "/api/exchanges", want: http.StatusUnauthorized},
		{name: "unknown json field", method: http.MethodPost, path: "/api/users", body: `{"pseudo":"x","unknown":true}`, want: http.StatusBadRequest},
		{name: "multiple json documents", method: http.MethodPost, path: "/api/users", body: `{"pseudo":"x"}{"pseudo":"y"}`, want: http.StatusBadRequest},
		{name: "empty json", method: http.MethodPost, path: "/api/users", want: http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := apiRequest(t, handler, tc.method, tc.path, tc.userID, tc.body)
			assertStatus(t, res, tc.want)
			if tc.allow != "" && res.Header().Get("Allow") != tc.allow {
				t.Fatalf("Allow=%q, expected %q", res.Header().Get("Allow"), tc.allow)
			}
		})
	}

	res := apiRequest(t, handler, http.MethodOptions, "/api/services", "", "")
	assertStatus(t, res, http.StatusNoContent)
	if res.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing CORS header")
	}
}

func TestServiceValidationTableDriven(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	svc := NewBarterService(store)
	owner := mustCreateUser(t, svc, "owner")
	other := mustCreateUser(t, svc, "other")

	skillTests := []struct {
		name   string
		actor  int
		skills []Skill
		kind   error
	}{
		{name: "forbidden", actor: other.ID, skills: []Skill{{Nom: "Jardinage", Niveau: "expert"}}, kind: ErrForbidden},
		{name: "empty", actor: owner.ID, skills: []Skill{{Nom: "", Niveau: "expert"}}, kind: ErrBadRequest},
		{name: "category", actor: owner.ID, skills: []Skill{{Nom: "Unknown", Niveau: "expert"}}, kind: ErrBadRequest},
		{name: "level", actor: owner.ID, skills: []Skill{{Nom: "Jardinage", Niveau: "master"}}, kind: ErrBadRequest},
		{name: "duplicate", actor: owner.ID, skills: []Skill{{Nom: "Jardinage", Niveau: "expert"}, {Nom: "Jardinage", Niveau: "expert"}}, kind: ErrBadRequest},
	}
	for _, tc := range skillTests {
		t.Run("skill "+tc.name, func(t *testing.T) {
			_, err := svc.ReplaceUserSkills(ctx, tc.actor, owner.ID, tc.skills)
			if !errors.Is(err, tc.kind) {
				t.Fatalf("error=%v, expected category=%v", err, tc.kind)
			}
		})
	}

	serviceTests := []struct {
		name  string
		offer Service
	}{
		{name: "title", offer: Service{Categorie: "Jardinage", DureeMinutes: 1, Credits: 1}},
		{name: "category", offer: Service{Titre: "x", Categorie: "Unknown", DureeMinutes: 1, Credits: 1}},
		{name: "duration", offer: Service{Titre: "x", Categorie: "Jardinage", Credits: 1}},
		{name: "credits", offer: Service{Titre: "x", Categorie: "Jardinage", DureeMinutes: 1}},
	}
	for _, tc := range serviceTests {
		t.Run("service "+tc.name, func(t *testing.T) {
			offer := tc.offer
			if _, err := svc.CreateService(ctx, owner.ID, &offer); !errors.Is(err, ErrBadRequest) {
				t.Fatalf("expected bad request, got %v", err)
			}
		})
	}

	if _, err := svc.UpdateUser(ctx, other.ID, &User{ID: owner.ID, Pseudo: "x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden update: %v", err)
	}
	if _, err := svc.UpdateUser(ctx, owner.ID, &User{ID: owner.ID}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected required username error: %v", err)
	}
}

func TestErrorAndPostgresHelpers(t *testing.T) {
	cause := errors.New("cause")
	tests := []struct {
		name string
		err  *AppError
		want string
	}{
		{name: "message", err: &AppError{Kind: ErrBadRequest, Msg: "public", Err: cause}, want: "public"},
		{name: "cause", err: &AppError{Err: cause}, want: "cause"},
		{name: "kind", err: &AppError{Kind: ErrConflict}, want: "conflict"},
		{name: "fallback", err: &AppError{}, want: "application error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.want {
				t.Fatalf("Error()=%q, expected %q", got, tc.want)
			}
		})
	}
	if !errors.Is(badRequestCause("invalid", cause), ErrBadRequest) || !errors.Is(conflictCause("conflict", cause), cause) {
		t.Fatal("invalid AppError chain")
	}
	if errors.Unwrap(&AppError{Err: cause}) != cause {
		t.Fatal("Unwrap must return the cause")
	}

	pqTests := []struct {
		name string
		err  error
		kind error
	}{
		{name: "active exchange", err: &pq.Error{Code: "23505", Constraint: "one_active_exchange_per_service"}, kind: ErrConflict},
		{name: "skill duplicate", err: &pq.Error{Code: "23505", Constraint: "user_skills_pkey"}, kind: ErrBadRequest},
		{name: "review duplicate", err: &pq.Error{Code: "23505", Constraint: "reviews_exchange_id_author_id_key"}, kind: ErrBadRequest},
		{name: "credit duplicate", err: &pq.Error{Code: "23505", Constraint: "one_credit_action_per_exchange"}, kind: ErrConflict},
		{name: "generic duplicate", err: &pq.Error{Code: "23505", Constraint: "other"}, kind: ErrConflict},
		{name: "foreign key", err: &pq.Error{Code: "23503"}, kind: ErrBadRequest},
		{name: "check", err: &pq.Error{Code: "23514"}, kind: ErrBadRequest},
	}
	for _, tc := range pqTests {
		t.Run(tc.name, func(t *testing.T) {
			if err := translatePostgresError(tc.err); !errors.Is(err, tc.kind) {
				t.Fatalf("category=%v, expected=%v", err, tc.kind)
			}
		})
	}
	if got := translatePostgresError(nil); got != nil {
		t.Fatalf("expected nil: %v", got)
	}
	if got := translatePostgresError(cause); got != cause {
		t.Fatalf("unknown error was modified: %v", got)
	}
	if !isRetryablePostgresError(&pq.Error{Code: "40001"}) || !isRetryablePostgresError(&pq.Error{Code: "40P01"}) || isRetryablePostgresError(cause) {
		t.Fatal("incorrect retryable error detection")
	}

	store := &PostgresStore{}
	called := false
	if err := store.RunInTransaction(context.Background(), func(TransactionStore) error { called = true; return cause }); err != cause || !called {
		t.Fatalf("invalid transaction fallback: called=%v err=%v", called, err)
	}
	if NewPostgresStore(nil) == nil {
		t.Fatal("nil PostgreSQL constructor result")
	}
	if err := checkRows(fakeSQLResult{rows: 0}, nil, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found: %v", err)
	}
	if err := checkRows(fakeSQLResult{rows: 1}, nil, "missing"); err != nil {
		t.Fatalf("expected success: %v", err)
	}
	if err := checkRows(nil, cause, "missing"); err != cause {
		t.Fatalf("expected cause: %v", err)
	}
	if err := waitForTransactionRetry(context.Background(), 0); err != nil {
		t.Fatalf("unexpected retry error: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitForTransactionRetry(cancelled, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
}

func TestRecoveryAndInternalErrorResponses(t *testing.T) {
	panicHandler := recoverMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	res := httptest.NewRecorder()
	panicHandler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	assertStatus(t, res, http.StatusInternalServerError)
	if strings.Contains(res.Body.String(), "boom") {
		t.Fatal("panic details must not be exposed")
	}

	res = httptest.NewRecorder()
	writeError(res, errors.New("secret sql"))
	assertStatus(t, res, http.StatusInternalServerError)
	if strings.Contains(res.Body.String(), "secret") {
		t.Fatal("internal error details must not be exposed")
	}
	for _, tc := range []struct {
		err  error
		want int
	}{
		{err: context.DeadlineExceeded, want: http.StatusGatewayTimeout},
		{err: context.Canceled, want: http.StatusRequestTimeout},
		{err: unauthorized("auth"), want: http.StatusUnauthorized},
		{err: forbidden("forbidden"), want: http.StatusForbidden},
		{err: notFound("missing"), want: http.StatusNotFound},
	} {
		res = httptest.NewRecorder()
		writeError(res, tc.err)
		assertStatus(t, res, tc.want)
	}
}

type fakeSQLResult struct {
	rows int64
}

func (r fakeSQLResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeSQLResult) RowsAffected() (int64, error) { return r.rows, nil }

func apiCreateUser(t *testing.T, handler http.Handler, pseudo string) User {
	t.Helper()
	res := apiRequest(t, handler, http.MethodPost, "/api/users", "", `{"pseudo":"`+pseudo+`"}`)
	assertStatus(t, res, http.StatusCreated)
	var user User
	decodeAPIResponse(t, res, &user)
	return user
}

func apiRequest(t *testing.T, handler http.Handler, method, path, userID, body string) *httptest.ResponseRecorder {
	t.Helper()
	var payload *bytes.Reader
	if body == "" {
		payload = bytes.NewReader(nil)
	} else {
		payload = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, payload)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func assertStatus(t *testing.T, res *httptest.ResponseRecorder, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("status=%d, expected=%d, body=%s", res.Code, want, res.Body.String())
	}
}

func decodeAPIResponse(t *testing.T, res *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(res.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode response %q: %v", res.Body.String(), err)
	}
}

var _ sql.Result = fakeSQLResult{}
