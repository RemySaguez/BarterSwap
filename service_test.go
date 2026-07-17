package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestCreateUserValidationAndWelcomeCredits(t *testing.T) {
	svc := NewBarterService(newMemoryStore())

	if _, err := svc.CreateUser(context.Background(), &User{Pseudo: ""}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected bad request, got %v", err)
	}

	user, err := svc.CreateUser(context.Background(), &User{Pseudo: "alice"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.ID == 0 {
		t.Fatal("expected generated id")
	}
	if user.CreditBalance != 10 {
		t.Fatalf("expected 10 welcome credits, got %d", user.CreditBalance)
	}
}

func TestCreateServiceRequiresOwnedSkill(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	svc := NewBarterService(store)
	user := mustCreateUser(t, svc, "alice")

	_, err := svc.CreateService(ctx, user.ID, &Service{
		Titre:        "Aide PC",
		Categorie:    "Informatique",
		DureeMinutes: 60,
		Credits:      2,
	})
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected bad request without skill, got %v", err)
	}

	if _, err := svc.ReplaceUserSkills(ctx, user.ID, user.ID, []Skill{{Nom: "Informatique", Niveau: "expert"}}); err != nil {
		t.Fatalf("replace skills: %v", err)
	}
	service, err := svc.CreateService(ctx, user.ID, &Service{
		Titre:        "Aide PC",
		Categorie:    "Informatique",
		DureeMinutes: 60,
		Credits:      2,
	})
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	if service.ProviderID != user.ID || !service.Actif {
		t.Fatalf("unexpected service: %+v", service)
	}
}

func TestExchangeLifecycleMovesCredits(t *testing.T) {
	ctx := context.Background()
	svc := NewBarterService(newMemoryStore())
	owner := mustCreateUser(t, svc, "owner")
	requester := mustCreateUser(t, svc, "requester")
	mustSkills(t, svc, owner.ID, []Skill{{Nom: "Jardinage", Niveau: "expert"}})
	service := mustService(t, svc, owner.ID, 4)

	exchange, err := svc.CreateExchange(ctx, requester.ID, service.ID)
	if err != nil {
		t.Fatalf("create exchange: %v", err)
	}
	if exchange.Status != StatusPending {
		t.Fatalf("expected pending, got %s", exchange.Status)
	}

	exchange, err = svc.AcceptExchange(ctx, owner.ID, exchange.ID)
	if err != nil {
		t.Fatalf("accept exchange: %v", err)
	}
	if exchange.Status != StatusAccepted {
		t.Fatalf("expected accepted, got %s", exchange.Status)
	}
	requesterAfterAccept, _ := svc.GetUser(ctx, requester.ID)
	if requesterAfterAccept.CreditBalance != 6 {
		t.Fatalf("expected requester balance 6 after blocking, got %d", requesterAfterAccept.CreditBalance)
	}

	exchange, err = svc.CompleteExchange(ctx, requester.ID, exchange.ID)
	if err != nil {
		t.Fatalf("complete exchange: %v", err)
	}
	if exchange.Status != StatusCompleted {
		t.Fatalf("expected completed, got %s", exchange.Status)
	}
	ownerAfterComplete, _ := svc.GetUser(ctx, owner.ID)
	if ownerAfterComplete.CreditBalance != 14 {
		t.Fatalf("expected owner balance 14, got %d", ownerAfterComplete.CreditBalance)
	}
}

func TestExchangeBusinessErrors(t *testing.T) {
	ctx := context.Background()
	svc := NewBarterService(newMemoryStore())
	owner := mustCreateUser(t, svc, "owner")
	requester := mustCreateUser(t, svc, "requester")
	mustSkills(t, svc, owner.ID, []Skill{{Nom: "Jardinage", Niveau: "expert"}})
	service := mustService(t, svc, owner.ID, 4)

	if _, err := svc.CreateExchange(ctx, owner.ID, service.ID); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected self-exchange bad request, got %v", err)
	}
	if _, err := svc.CreateExchange(ctx, requester.ID, service.ID); err != nil {
		t.Fatalf("create first exchange: %v", err)
	}
	if _, err := svc.CreateExchange(ctx, requester.ID, service.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict for already reserved service, got %v", err)
	}
}

func TestExchangeExitCreditRulesTableDriven(t *testing.T) {
	tests := []struct {
		name            string
		accept          bool
		transition      string
		wantStatus      string
		wantBalance     int
		wantRefundCount int
	}{
		{name: "reject pending without refund", transition: "reject", wantStatus: StatusRejected, wantBalance: 10},
		{name: "cancel pending without refund", transition: "cancel", wantStatus: StatusCancelled, wantBalance: 10},
		{name: "cancel accepted with one refund", accept: true, transition: "cancel", wantStatus: StatusCancelled, wantBalance: 10, wantRefundCount: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store := newMemoryStore()
			svc := NewBarterService(store)
			owner := mustCreateUser(t, svc, "owner")
			requester := mustCreateUser(t, svc, "requester")
			mustSkills(t, svc, owner.ID, []Skill{{Nom: "Jardinage", Niveau: "expert"}})
			service := mustService(t, svc, owner.ID, 3)
			exchange, err := svc.CreateExchange(ctx, requester.ID, service.ID)
			if err != nil {
				t.Fatalf("create exchange: %v", err)
			}
			if tc.accept {
				if _, err := svc.AcceptExchange(ctx, owner.ID, exchange.ID); err != nil {
					t.Fatalf("accept exchange: %v", err)
				}
			}

			var updated *Exchange
			switch tc.transition {
			case "reject":
				updated, err = svc.RejectExchange(ctx, owner.ID, exchange.ID)
			case "cancel":
				updated, err = svc.CancelExchange(ctx, requester.ID, exchange.ID)
			default:
				t.Fatalf("unsupported test transition %q", tc.transition)
			}
			if err != nil {
				t.Fatalf("%s exchange: %v", tc.transition, err)
			}
			if updated.Status != tc.wantStatus {
				t.Fatalf("status=%s, want %s", updated.Status, tc.wantStatus)
			}

			user, err := svc.GetUser(ctx, requester.ID)
			if err != nil {
				t.Fatalf("get requester: %v", err)
			}
			if user.CreditBalance != tc.wantBalance {
				t.Fatalf("balance=%d, want %d", user.CreditBalance, tc.wantBalance)
			}

			refunds := 0
			for _, transaction := range store.creditTxs {
				if transaction.ExchangeID == exchange.ID && transaction.Type == "refund" {
					refunds++
				}
			}
			if refunds != tc.wantRefundCount {
				t.Fatalf("refund entries=%d, want %d", refunds, tc.wantRefundCount)
			}
		})
	}
}

func TestReviewRules(t *testing.T) {
	ctx := context.Background()
	svc := NewBarterService(newMemoryStore())
	owner := mustCreateUser(t, svc, "owner")
	requester := mustCreateUser(t, svc, "requester")
	mustSkills(t, svc, owner.ID, []Skill{{Nom: "Jardinage", Niveau: "expert"}})
	service := mustService(t, svc, owner.ID, 2)
	exchange, _ := svc.CreateExchange(ctx, requester.ID, service.ID)

	if _, err := svc.CreateReview(ctx, requester.ID, exchange.ID, &Review{Note: 5}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected bad request for non-completed exchange, got %v", err)
	}
	_, _ = svc.AcceptExchange(ctx, owner.ID, exchange.ID)
	_, _ = svc.CompleteExchange(ctx, owner.ID, exchange.ID)
	review, err := svc.CreateReview(ctx, requester.ID, exchange.ID, &Review{Note: 5, Commentaire: "Parfait"})
	if err != nil {
		t.Fatalf("create review: %v", err)
	}
	if review.TargetID != owner.ID {
		t.Fatalf("expected target owner %d, got %d", owner.ID, review.TargetID)
	}
	if _, err := svc.CreateReview(ctx, requester.ID, exchange.ID, &Review{Note: 4}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected bad request for duplicate review, got %v", err)
	}
}

func TestAPIRejectsEmptyPseudo(t *testing.T) {
	api := NewAPI(NewBarterService(newMemoryStore()))
	req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"pseudo":""}`))
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAPICreatesExchange(t *testing.T) {
	store := newMemoryStore()
	svc := NewBarterService(store)
	owner := mustCreateUser(t, svc, "owner")
	requester := mustCreateUser(t, svc, "requester")
	mustSkills(t, svc, owner.ID, []Skill{{Nom: "Jardinage", Niveau: "expert"}})
	service := mustService(t, svc, owner.ID, 2)

	body, _ := json.Marshal(map[string]int{"service_id": service.ID})
	req := httptest.NewRequest(http.MethodPost, "/api/exchanges", bytes.NewReader(body))
	req.Header.Set("X-User-ID", strconv.Itoa(requester.ID))
	rec := httptest.NewRecorder()
	NewAPI(svc).ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
}

func mustCreateUser(t *testing.T, svc *BarterService, pseudo string) *User {
	t.Helper()
	user, err := svc.CreateUser(context.Background(), &User{Pseudo: pseudo})
	if err != nil {
		t.Fatalf("create user %s: %v", pseudo, err)
	}
	return user
}

func mustSkills(t *testing.T, svc *BarterService, userID int, skills []Skill) {
	t.Helper()
	if _, err := svc.ReplaceUserSkills(context.Background(), userID, userID, skills); err != nil {
		t.Fatalf("replace skills: %v", err)
	}
}

func mustService(t *testing.T, svc *BarterService, ownerID int, credits int) *Service {
	t.Helper()
	service, err := svc.CreateService(context.Background(), ownerID, &Service{
		Titre:        "Taille haie",
		Categorie:    "Jardinage",
		DureeMinutes: 60,
		Credits:      credits,
		Ville:        "Lyon",
	})
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	return service
}

type memoryStore struct {
	nextUserID       int
	nextServiceID    int
	nextExchangeID   int
	nextCreditTxID   int
	nextReviewID     int
	users            map[int]User
	skills           map[int][]Skill
	services         map[int]Service
	exchanges        map[int]Exchange
	creditTxs        []CreditTransaction
	reviews          map[int]Review
	reviewByExchange map[int]map[int]bool
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		nextUserID:       1,
		nextServiceID:    1,
		nextExchangeID:   1,
		nextCreditTxID:   1,
		nextReviewID:     1,
		users:            make(map[int]User),
		skills:           make(map[int][]Skill),
		services:         make(map[int]Service),
		exchanges:        make(map[int]Exchange),
		reviews:          make(map[int]Review),
		reviewByExchange: make(map[int]map[int]bool),
	}
}

func (m *memoryStore) RunInTransaction(ctx context.Context, fn func(TransactionStore) error) error {
	return fn(m)
}

func (m *memoryStore) Ping(ctx context.Context) error {
	return nil
}

func (m *memoryStore) CreateUser(ctx context.Context, user *User) error {
	user.ID = m.nextUserID
	m.nextUserID++
	user.CreatedAt = "2026-01-01T00:00:00Z"
	m.users[user.ID] = *user
	return nil
}

func (m *memoryStore) GetUser(ctx context.Context, id int) (*User, error) {
	user, ok := m.users[id]
	if !ok {
		return nil, notFound("user not found")
	}
	return &user, nil
}

func (m *memoryStore) UpdateUser(ctx context.Context, user *User) error {
	current, ok := m.users[user.ID]
	if !ok {
		return notFound("user not found")
	}
	user.CreatedAt = current.CreatedAt
	m.users[user.ID] = *user
	return nil
}

func (m *memoryStore) ReplaceUserSkills(ctx context.Context, userID int, skills []Skill) error {
	if _, ok := m.users[userID]; !ok {
		return notFound("user not found")
	}
	m.skills[userID] = append([]Skill(nil), skills...)
	return nil
}

func (m *memoryStore) GetUserSkills(ctx context.Context, userID int) ([]Skill, error) {
	return append([]Skill{}, m.skills[userID]...), nil
}

func (m *memoryStore) CreateService(ctx context.Context, service *Service) error {
	service.ID = m.nextServiceID
	m.nextServiceID++
	service.CreatedAt = "2026-01-01T00:00:00Z"
	m.services[service.ID] = *service
	return nil
}

func (m *memoryStore) GetService(ctx context.Context, id int) (*Service, error) {
	service, ok := m.services[id]
	if !ok {
		return nil, notFound("service not found")
	}
	return &service, nil
}

func (m *memoryStore) ListServices(ctx context.Context, filters ServiceFilters) ([]Service, error) {
	out := make([]Service, 0)
	for _, service := range m.services {
		if !service.Actif {
			continue
		}
		if filters.Categorie != "" && service.Categorie != filters.Categorie {
			continue
		}
		if filters.Ville != "" && service.Ville != filters.Ville {
			continue
		}
		if filters.Search != "" && !strings.Contains(strings.ToLower(service.Titre+" "+service.Description), strings.ToLower(filters.Search)) {
			continue
		}
		out = append(out, service)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memoryStore) UpdateService(ctx context.Context, service *Service) error {
	current, ok := m.services[service.ID]
	if !ok {
		return notFound("service not found")
	}
	service.CreatedAt = current.CreatedAt
	m.services[service.ID] = *service
	return nil
}

func (m *memoryStore) DeleteService(ctx context.Context, id int) error {
	service, ok := m.services[id]
	if !ok {
		return notFound("service not found")
	}
	service.Actif = false
	m.services[id] = service
	return nil
}

func (m *memoryStore) HasUserSkill(ctx context.Context, userID int, category string) (bool, error) {
	for _, skill := range m.skills[userID] {
		if skill.Nom == category {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) CreateExchange(ctx context.Context, exchange *Exchange) error {
	exchange.ID = m.nextExchangeID
	m.nextExchangeID++
	exchange.CreatedAt = "2026-01-01T00:00:00Z"
	exchange.UpdatedAt = exchange.CreatedAt
	m.exchanges[exchange.ID] = *exchange
	return nil
}

func (m *memoryStore) GetExchange(ctx context.Context, id int) (*Exchange, error) {
	exchange, ok := m.exchanges[id]
	if !ok {
		return nil, notFound("exchange not found")
	}
	return &exchange, nil
}

func (m *memoryStore) ListExchangesForUser(ctx context.Context, userID int, status string) ([]Exchange, error) {
	out := make([]Exchange, 0)
	for _, exchange := range m.exchanges {
		if exchange.RequesterID != userID && exchange.OwnerID != userID {
			continue
		}
		if status != "" && exchange.Status != status {
			continue
		}
		out = append(out, exchange)
	}
	return out, nil
}

func (m *memoryStore) HasActiveExchangeForService(ctx context.Context, serviceID int) (bool, error) {
	for _, exchange := range m.exchanges {
		if exchange.ServiceID == serviceID && (exchange.Status == StatusPending || exchange.Status == StatusAccepted) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) SetExchangeStatus(ctx context.Context, id int, status string) error {
	exchange, ok := m.exchanges[id]
	if !ok {
		return notFound("exchange not found")
	}
	exchange.Status = status
	exchange.UpdatedAt = "2026-01-01T00:00:01Z"
	m.exchanges[id] = exchange
	return nil
}

func (m *memoryStore) AddCreditTransaction(ctx context.Context, tx *CreditTransaction) error {
	tx.ID = m.nextCreditTxID
	m.nextCreditTxID++
	tx.CreatedAt = "2026-01-01T00:00:00Z"
	m.creditTxs = append(m.creditTxs, *tx)
	return nil
}

func (m *memoryStore) CreditBalance(ctx context.Context, userID int) (int, error) {
	total := 0
	for _, tx := range m.creditTxs {
		if tx.UserID == userID {
			total += tx.Montant
		}
	}
	return total, nil
}

func (m *memoryStore) CreateReview(ctx context.Context, review *Review) error {
	if m.reviewByExchange[review.ExchangeID] == nil {
		m.reviewByExchange[review.ExchangeID] = make(map[int]bool)
	}
	if m.reviewByExchange[review.ExchangeID][review.AuthorID] {
		return badRequest("a review has already been submitted for this exchange")
	}
	review.ID = m.nextReviewID
	m.nextReviewID++
	review.CreatedAt = "2026-01-01T00:00:00Z"
	m.reviews[review.ID] = *review
	m.reviewByExchange[review.ExchangeID][review.AuthorID] = true
	return nil
}

func (m *memoryStore) ListReviewsForUser(ctx context.Context, userID int) ([]Review, error) {
	out := make([]Review, 0)
	for _, review := range m.reviews {
		if review.TargetID == userID {
			out = append(out, review)
		}
	}
	return out, nil
}

func (m *memoryStore) ListReviewsForService(ctx context.Context, serviceID int) ([]Review, error) {
	out := make([]Review, 0)
	for _, review := range m.reviews {
		exchange := m.exchanges[review.ExchangeID]
		if exchange.ServiceID == serviceID {
			out = append(out, review)
		}
	}
	return out, nil
}

func (m *memoryStore) HasReviewByAuthor(ctx context.Context, exchangeID int, authorID int) (bool, error) {
	return m.reviewByExchange[exchangeID][authorID], nil
}

func (m *memoryStore) UserStats(ctx context.Context, userID int) (*UserStats, error) {
	if _, ok := m.users[userID]; !ok {
		return nil, notFound("user not found")
	}
	stats := &UserStats{UserID: userID}
	stats.CreditBalance, _ = m.CreditBalance(ctx, userID)
	for _, service := range m.services {
		if service.ProviderID == userID && service.Actif {
			stats.ServicesActifs++
		}
	}
	for _, exchange := range m.exchanges {
		if exchange.Status == StatusCompleted && (exchange.RequesterID == userID || exchange.OwnerID == userID) {
			stats.EchangesCompletes++
		}
	}
	totalNotes := 0
	for _, review := range m.reviews {
		if review.TargetID == userID {
			stats.NbAvis++
			totalNotes += review.Note
		}
	}
	if stats.NbAvis > 0 {
		stats.NoteMoyenne = float64(totalNotes) / float64(stats.NbAvis)
	}
	for _, tx := range m.creditTxs {
		if tx.UserID != userID {
			continue
		}
		exchange, hasExchange := m.exchanges[tx.ExchangeID]
		if !hasExchange || exchange.Status != StatusCompleted {
			continue
		}
		if tx.Type == "earn" && tx.Montant > 0 {
			stats.TotalGagne += tx.Montant
		}
		if tx.Type == "spend" && tx.Montant < 0 {
			stats.TotalDepense += -tx.Montant
		}
	}
	return stats, nil
}
