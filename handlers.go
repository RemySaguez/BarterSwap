package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type API struct {
	service *BarterService
}

func NewAPI(service *BarterService) http.Handler {
	api := &API{service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/users", api.users)
	mux.HandleFunc("/api/users/", api.userByID)
	mux.HandleFunc("/api/services", api.services)
	mux.HandleFunc("/api/services/", api.serviceByID)
	mux.HandleFunc("/api/exchanges", api.exchanges)
	mux.HandleFunc("/api/exchanges/", api.exchangeByID)
	return recoverMiddleware(corsMiddleware(loggingMiddleware(mux)))
}

func (api *API) users(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/users" {
		writeError(w, notFound("route introuvable"))
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	var user User
	if err := decodeJSON(r, &user); err != nil {
		writeError(w, err)
		return
	}
	created, err := api.service.CreateUser(ctx, &user)
	writeJSONOrError(w, http.StatusCreated, created, err)
}

func (api *API) userByID(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path, "/api/users/")
	if len(parts) == 0 {
		writeError(w, notFound("route introuvable"))
		return
	}
	id, err := atoi(parts[0], "id utilisateur invalide")
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		user, err := api.service.GetUser(ctx, id)
		writeJSONOrError(w, http.StatusOK, user, err)
	case len(parts) == 1 && r.Method == http.MethodPut:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		var user User
		if err := decodeJSON(r, &user); err != nil {
			writeError(w, err)
			return
		}
		user.ID = id
		updated, err := api.service.UpdateUser(ctx, actorID, &user)
		writeJSONOrError(w, http.StatusOK, updated, err)
	case len(parts) == 2 && parts[1] == "skills" && r.Method == http.MethodGet:
		if _, err := api.service.store.GetUser(ctx, id); err != nil {
			writeError(w, err)
			return
		}
		skills, err := api.service.store.GetUserSkills(ctx, id)
		writeJSONOrError(w, http.StatusOK, skills, err)
	case len(parts) == 2 && parts[1] == "skills" && r.Method == http.MethodPut:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		var skills []Skill
		if err := decodeJSON(r, &skills); err != nil {
			writeError(w, err)
			return
		}
		updated, err := api.service.ReplaceUserSkills(ctx, actorID, id, skills)
		writeJSONOrError(w, http.StatusOK, updated, err)
	case len(parts) == 2 && parts[1] == "reviews" && r.Method == http.MethodGet:
		if _, err := api.service.store.GetUser(ctx, id); err != nil {
			writeError(w, err)
			return
		}
		reviews, err := api.service.store.ListReviewsForUser(ctx, id)
		writeJSONOrError(w, http.StatusOK, reviews, err)
	case len(parts) == 2 && parts[1] == "stats" && r.Method == http.MethodGet:
		stats, err := api.service.store.UserStats(ctx, id)
		writeJSONOrError(w, http.StatusOK, stats, err)
	default:
		writeError(w, notFound("route introuvable"))
	}
}

func (api *API) services(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	switch r.Method {
	case http.MethodGet:
		filters := ServiceFilters{
			Categorie: r.URL.Query().Get("categorie"),
			Ville:     r.URL.Query().Get("ville"),
			Search:    r.URL.Query().Get("search"),
		}
		services, err := api.service.store.ListServices(ctx, filters)
		writeJSONOrError(w, http.StatusOK, services, err)
	case http.MethodPost:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		var service ServiceOffer
		if err := decodeJSON(r, &service); err != nil {
			writeError(w, err)
			return
		}
		created, err := api.service.CreateService(ctx, actorID, &service)
		writeJSONOrError(w, http.StatusCreated, created, err)
	default:
		methodNotAllowed(w)
	}
}

func (api *API) serviceByID(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path, "/api/services/")
	if len(parts) == 0 {
		writeError(w, notFound("route introuvable"))
		return
	}
	id, err := atoi(parts[0], "id service invalide")
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		service, err := api.service.store.GetService(ctx, id)
		writeJSONOrError(w, http.StatusOK, service, err)
	case len(parts) == 1 && r.Method == http.MethodPut:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		var service ServiceOffer
		if err := decodeJSON(r, &service); err != nil {
			writeError(w, err)
			return
		}
		service.ID = id
		updated, err := api.service.UpdateService(ctx, actorID, &service)
		writeJSONOrError(w, http.StatusOK, updated, err)
	case len(parts) == 1 && r.Method == http.MethodDelete:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSONOrError(w, http.StatusOK, map[string]string{"status": "deleted"}, api.service.DeleteService(ctx, actorID, id))
	case len(parts) == 2 && parts[1] == "reviews" && r.Method == http.MethodGet:
		if _, err := api.service.store.GetService(ctx, id); err != nil {
			writeError(w, err)
			return
		}
		reviews, err := api.service.store.ListReviewsForService(ctx, id)
		writeJSONOrError(w, http.StatusOK, reviews, err)
	default:
		writeError(w, notFound("route introuvable"))
	}
}

func (api *API) exchanges(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	actorID, err := requireUserID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		exchanges, err := api.service.store.ListExchangesForUser(ctx, actorID, r.URL.Query().Get("status"))
		writeJSONOrError(w, http.StatusOK, exchanges, err)
	case http.MethodPost:
		var payload struct {
			ServiceID int `json:"service_id"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, err)
			return
		}
		if payload.ServiceID <= 0 {
			writeError(w, badRequest("service_id obligatoire"))
			return
		}
		exchange, err := api.service.CreateExchange(ctx, actorID, payload.ServiceID)
		writeJSONOrError(w, http.StatusCreated, exchange, err)
	default:
		methodNotAllowed(w)
	}
}

func (api *API) exchangeByID(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path, "/api/exchanges/")
	if len(parts) == 0 {
		writeError(w, notFound("route introuvable"))
		return
	}
	id, err := atoi(parts[0], "id échange invalide")
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		exchange, err := api.service.store.GetExchange(ctx, id)
		writeJSONOrError(w, http.StatusOK, exchange, err)
	case len(parts) == 2 && r.Method == http.MethodPut:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		var exchange *Exchange
		switch parts[1] {
		case "accept":
			exchange, err = api.service.AcceptExchange(ctx, actorID, id)
		case "reject":
			exchange, err = api.service.RejectExchange(ctx, actorID, id)
		case "complete":
			exchange, err = api.service.CompleteExchange(ctx, actorID, id)
		case "cancel":
			exchange, err = api.service.CancelExchange(ctx, actorID, id)
		default:
			writeError(w, notFound("route introuvable"))
			return
		}
		writeJSONOrError(w, http.StatusOK, exchange, err)
	case len(parts) == 2 && parts[1] == "review" && r.Method == http.MethodPost:
		actorID, err := requireUserID(r)
		if err != nil {
			writeError(w, err)
			return
		}
		var review Review
		if err := decodeJSON(r, &review); err != nil {
			writeError(w, err)
			return
		}
		created, err := api.service.CreateReview(ctx, actorID, id, &review)
		writeJSONOrError(w, http.StatusCreated, created, err)
	default:
		writeError(w, notFound("route introuvable"))
	}
}

func splitPath(path string, prefix string) []string {
	trimmed := strings.Trim(strings.TrimPrefix(path, prefix), "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func requireUserID(r *http.Request) (int, error) {
	raw := r.Header.Get("X-User-ID")
	if raw == "" {
		return 0, unauthorized("header X-User-ID obligatoire")
	}
	return atoi(raw, "header X-User-ID invalide")
}

func atoi(raw string, msg string) (int, error) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, badRequest(msg)
	}
	return id, nil
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return badRequest("json invalide: %v", err)
	}
	return nil
}

func writeJSONOrError(w http.ResponseWriter, status int, body any, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrBadRequest):
		status = http.StatusBadRequest
	case errors.Is(err, ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrConflict):
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "méthode non autorisée"})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start))
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-User-ID")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}