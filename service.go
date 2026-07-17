package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	// StatusPending identifies an exchange request waiting for a decision.
	StatusPending = "pending"
	// StatusAccepted identifies an accepted exchange with reserved credits.
	StatusAccepted = "accepted"
	// StatusRejected identifies a request rejected by the service owner.
	StatusRejected = "rejected"
	// StatusCancelled identifies an exchange cancelled by either participant.
	StatusCancelled = "cancelled"
	// StatusCompleted identifies a completed and settled exchange.
	StatusCompleted = "completed"
)

var validCategories = map[string]bool{
	"Informatique": true,
	"Jardinage":    true,
	"Bricolage":    true,
	"Cuisine":      true,
	"Musique":      true,
	"Langues":      true,
	"Sport":        true,
	"Tutorat":      true,
	"Déménagement": true,
	"Photographie": true,
	"Animalier":    true,
	"Couture":      true,
	"Autre":        true,
}

var validLevels = map[string]bool{
	"débutant":      true,
	"intermédiaire": true,
	"expert":        true,
}

var validStatuses = map[string]bool{
	StatusPending:   true,
	StatusAccepted:  true,
	StatusRejected:  true,
	StatusCancelled: true,
	StatusCompleted: true,
}

// BarterService contains the application use cases for users, service offers,
// exchanges, credits, and reviews.
type BarterService struct {
	store ApplicationStore
}

// NewBarterService wires the application layer to persistence ports.
func NewBarterService(store ApplicationStore) *BarterService {
	return &BarterService{store: store}
}

// CreateUser creates an account and grants ten welcome credits atomically.
func (s *BarterService) CreateUser(ctx context.Context, user *User) (*User, error) {
	if strings.TrimSpace(user.Pseudo) == "" {
		return nil, badRequest("username is required")
	}
	user.Pseudo = strings.TrimSpace(user.Pseudo)
	if err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		if err := tx.CreateUser(ctx, user); err != nil {
			return err
		}
		return tx.AddCreditTransaction(ctx, &CreditTransaction{
			UserID:  user.ID,
			Montant: 10,
			Type:    "earn",
		})
	}); err != nil {
		return nil, wrapStoreError("create user", err)
	}
	return s.GetUser(ctx, user.ID)
}

// GetUser returns a public profile with skills and its ledger balance.
func (s *BarterService) GetUser(ctx context.Context, id int) (*User, error) {
	user, err := s.store.GetUser(ctx, id)
	if err != nil {
		return nil, wrapStoreError("get user", err)
	}
	skills, err := s.store.GetUserSkills(ctx, id)
	if err != nil {
		return nil, wrapStoreError("get user skills", err)
	}
	balance, err := s.store.CreditBalance(ctx, id)
	if err != nil {
		return nil, wrapStoreError("calculate credit balance", err)
	}
	user.Skills = skills
	user.CreditBalance = balance
	return user, nil
}

// UpdateUser updates the authenticated user's profile.
func (s *BarterService) UpdateUser(ctx context.Context, actorID int, user *User) (*User, error) {
	if actorID != user.ID {
		return nil, forbidden("you may only update your own profile")
	}
	if strings.TrimSpace(user.Pseudo) == "" {
		return nil, badRequest("username is required")
	}
	user.Pseudo = strings.TrimSpace(user.Pseudo)
	if err := s.store.UpdateUser(ctx, user); err != nil {
		return nil, wrapStoreError("update user", err)
	}
	return s.GetUser(ctx, user.ID)
}

// ReplaceUserSkills atomically replaces all skills owned by a user.
func (s *BarterService) ReplaceUserSkills(ctx context.Context, actorID int, userID int, skills []Skill) ([]Skill, error) {
	if actorID != userID {
		return nil, forbidden("you may only update your own skills")
	}
	seen := make(map[string]bool, len(skills))
	for i := range skills {
		skills[i].Nom = strings.TrimSpace(skills[i].Nom)
		skills[i].Niveau = strings.TrimSpace(skills[i].Niveau)
		if skills[i].Nom == "" || skills[i].Niveau == "" {
			return nil, badRequest("skill name and level are required")
		}
		if !validCategories[skills[i].Nom] {
			return nil, badRequest("invalid skill category: %s", skills[i].Nom)
		}
		if !validLevels[skills[i].Niveau] {
			return nil, badRequest("invalid skill level: %s", skills[i].Niveau)
		}
		if seen[skills[i].Nom] {
			return nil, badRequest("duplicate skill: %s", skills[i].Nom)
		}
		seen[skills[i].Nom] = true
	}
	if err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		return tx.ReplaceUserSkills(ctx, userID, skills)
	}); err != nil {
		return nil, wrapStoreError("replace user skills", err)
	}
	updated, err := s.store.GetUserSkills(ctx, userID)
	return updated, wrapStoreError("get user skills", err)
}

// ListServices returns active listings filtered by the server.
func (s *BarterService) ListServices(ctx context.Context, filters ServiceFilters) ([]Service, error) {
	filters.Categorie = strings.TrimSpace(filters.Categorie)
	filters.Ville = strings.TrimSpace(filters.Ville)
	filters.Search = strings.TrimSpace(filters.Search)
	if filters.Categorie != "" && !validCategories[filters.Categorie] {
		return nil, badRequest("invalid category")
	}
	services, err := s.store.ListServices(ctx, filters)
	return services, wrapStoreError("list services", err)
}

// GetService returns a service listing.
func (s *BarterService) GetService(ctx context.Context, serviceID int) (*Service, error) {
	service, err := s.store.GetService(ctx, serviceID)
	return service, wrapStoreError("get service", err)
}

// ListServiceReviews returns reviews associated with a service.
func (s *BarterService) ListServiceReviews(ctx context.Context, serviceID int) ([]Review, error) {
	if _, err := s.store.GetService(ctx, serviceID); err != nil {
		return nil, wrapStoreError("get service", err)
	}
	reviews, err := s.store.ListReviewsForService(ctx, serviceID)
	return reviews, wrapStoreError("list service reviews", err)
}

// CreateService publishes a listing for a skill owned by the actor.
func (s *BarterService) CreateService(ctx context.Context, actorID int, service *Service) (*Service, error) {
	service.ProviderID = actorID
	if _, err := s.store.GetUser(ctx, actorID); err != nil {
		return nil, wrapStoreError("get user", err)
	}
	if err := validateService(service); err != nil {
		return nil, err
	}
	hasSkill, err := s.store.HasUserSkill(ctx, actorID, service.Categorie)
	if err != nil {
		return nil, wrapStoreError("check user skill", err)
	}
	if !hasSkill {
		return nil, badRequest("the user does not own skill %q", service.Categorie)
	}
	service.Actif = true
	if err := s.store.CreateService(ctx, service); err != nil {
		return nil, wrapStoreError("create service", err)
	}
	return s.GetService(ctx, service.ID)
}

// UpdateService updates a listing owned by the actor.
func (s *BarterService) UpdateService(ctx context.Context, actorID int, service *Service) (*Service, error) {
	current, err := s.store.GetService(ctx, service.ID)
	if err != nil {
		return nil, wrapStoreError("get service", err)
	}
	if current.ProviderID != actorID {
		return nil, forbidden("you may only update your own services")
	}
	reserved, err := s.store.HasActiveExchangeForService(ctx, service.ID)
	if err != nil {
		return nil, wrapStoreError("check active exchanges", err)
	}
	if reserved {
		return nil, conflict("a reserved service cannot be updated")
	}
	service.ProviderID = actorID
	if err := validateService(service); err != nil {
		return nil, err
	}
	hasSkill, err := s.store.HasUserSkill(ctx, actorID, service.Categorie)
	if err != nil {
		return nil, wrapStoreError("check user skill", err)
	}
	if !hasSkill {
		return nil, badRequest("the user does not own skill %q", service.Categorie)
	}
	if err := s.store.UpdateService(ctx, service); err != nil {
		return nil, wrapStoreError("update service", err)
	}
	return s.GetService(ctx, service.ID)
}

// DeleteService deactivates a listing owned by the actor.
func (s *BarterService) DeleteService(ctx context.Context, actorID int, serviceID int) error {
	service, err := s.store.GetService(ctx, serviceID)
	if err != nil {
		return wrapStoreError("get service", err)
	}
	if service.ProviderID != actorID {
		return forbidden("you may only delete your own services")
	}
	reserved, err := s.store.HasActiveExchangeForService(ctx, serviceID)
	if err != nil {
		return wrapStoreError("check active exchanges", err)
	}
	if reserved {
		return conflict("a reserved service cannot be deleted")
	}
	return wrapStoreError("delete service", s.store.DeleteService(ctx, serviceID))
}

// ListExchanges returns exchanges sent or received by the actor.
func (s *BarterService) ListExchanges(ctx context.Context, actorID int, status string) ([]Exchange, error) {
	if _, err := s.store.GetUser(ctx, actorID); err != nil {
		return nil, wrapStoreError("get user", err)
	}
	status = strings.TrimSpace(status)
	if status != "" && !validStatuses[status] {
		return nil, badRequest("invalid exchange status")
	}
	exchanges, err := s.store.ListExchangesForUser(ctx, actorID, status)
	return exchanges, wrapStoreError("list exchanges", err)
}

// GetExchange returns an exchange visible only to its participants.
func (s *BarterService) GetExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	exchange, err := s.store.GetExchange(ctx, exchangeID)
	if err != nil {
		return nil, wrapStoreError("get exchange", err)
	}
	if exchange.RequesterID != actorID && exchange.OwnerID != actorID {
		return nil, forbidden("only participants may view this exchange")
	}
	return exchange, nil
}

// CreateExchange requests an active service in one atomic transaction.
func (s *BarterService) CreateExchange(ctx context.Context, requesterID int, serviceID int) (*Exchange, error) {
	var created *Exchange
	err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		if _, err := tx.GetUser(ctx, requesterID); err != nil {
			return err
		}
		service, err := tx.GetService(ctx, serviceID)
		if err != nil {
			return err
		}
		if !service.Actif {
			return badRequest("this service is not active")
		}
		if service.ProviderID == requesterID {
			return badRequest("you cannot request your own service")
		}
		balance, err := tx.CreditBalance(ctx, requesterID)
		if err != nil {
			return err
		}
		if balance < service.Credits {
			return badRequest("insufficient credits")
		}
		exists, err := tx.HasActiveExchangeForService(ctx, serviceID)
		if err != nil {
			return err
		}
		if exists {
			return conflict("this service already has a pending or accepted exchange")
		}
		ex := &Exchange{
			ServiceID:   service.ID,
			RequesterID: requesterID,
			OwnerID:     service.ProviderID,
			Status:      StatusPending,
		}
		if err := tx.CreateExchange(ctx, ex); err != nil {
			return err
		}
		created = ex
		return nil
	})
	if err != nil {
		return nil, wrapStoreError("create exchange", err)
	}
	return created, nil
}

// AcceptExchange reserves requester credits and changes status atomically.
func (s *BarterService) AcceptExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.OwnerID != actorID {
			return forbidden("only the service owner may accept the exchange")
		}
		if !service.Actif {
			return badRequest("this service is no longer active")
		}
		if ex.Status != StatusPending {
			return badRequest("only a pending exchange can be accepted")
		}
		balance, err := tx.CreditBalance(ctx, ex.RequesterID)
		if err != nil {
			return err
		}
		if balance < service.Credits {
			return badRequest("insufficient credits")
		}
		if err := tx.AddCreditTransaction(ctx, &CreditTransaction{
			UserID:     ex.RequesterID,
			ExchangeID: ex.ID,
			Montant:    -service.Credits,
			Type:       "spend",
		}); err != nil {
			return err
		}
		return tx.SetExchangeStatus(ctx, ex.ID, StatusAccepted)
	}); err != nil {
		return nil, wrapStoreError("accept exchange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// RejectExchange rejects a pending request without creating a refund because
// credits are only reserved when an exchange is accepted.
func (s *BarterService) RejectExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.changeExchangeStatus(ctx, actorID, exchangeID, StatusPending, StatusRejected, true); err != nil {
		return nil, wrapStoreError("reject exchange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// CompleteExchange credits the owner and completes the exchange atomically.
func (s *BarterService) CompleteExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.RequesterID != actorID && ex.OwnerID != actorID {
			return forbidden("only participants may complete the exchange")
		}
		if ex.Status != StatusAccepted {
			return badRequest("only an accepted exchange can be completed")
		}
		if err := tx.AddCreditTransaction(ctx, &CreditTransaction{
			UserID:     ex.OwnerID,
			ExchangeID: ex.ID,
			Montant:    service.Credits,
			Type:       "earn",
		}); err != nil {
			return err
		}
		return tx.SetExchangeStatus(ctx, ex.ID, StatusCompleted)
	}); err != nil {
		return nil, wrapStoreError("complete exchange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// CancelExchange cancels a pending or accepted exchange. A refund is appended
// only when credits were previously reserved by acceptance.
func (s *BarterService) CancelExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.RequesterID != actorID && ex.OwnerID != actorID {
			return forbidden("only participants may cancel the exchange")
		}
		if ex.Status != StatusPending && ex.Status != StatusAccepted {
			return badRequest("only a pending or accepted exchange can be cancelled")
		}
		if ex.Status == StatusAccepted {
			if err := tx.AddCreditTransaction(ctx, &CreditTransaction{
				UserID:     ex.RequesterID,
				ExchangeID: ex.ID,
				Montant:    service.Credits,
				Type:       "refund",
			}); err != nil {
				return err
			}
		}
		return tx.SetExchangeStatus(ctx, ex.ID, StatusCancelled)
	}); err != nil {
		return nil, wrapStoreError("cancel exchange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// CreateReview records one review per participant and completed exchange.
func (s *BarterService) CreateReview(ctx context.Context, actorID int, exchangeID int, review *Review) (*Review, error) {
	if review.Note < 1 || review.Note > 5 {
		return nil, badRequest("rating must be between 1 and 5")
	}
	if err := s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		ex, err := tx.GetExchange(ctx, exchangeID)
		if err != nil {
			return err
		}
		if ex.Status != StatusCompleted {
			return badRequest("the exchange must be completed before it can be reviewed")
		}
		if actorID != ex.RequesterID && actorID != ex.OwnerID {
			return forbidden("only participants may review the exchange")
		}
		already, err := tx.HasReviewByAuthor(ctx, exchangeID, actorID)
		if err != nil {
			return err
		}
		if already {
			return badRequest("a review has already been submitted for this exchange")
		}
		targetID := ex.OwnerID
		if actorID == ex.OwnerID {
			targetID = ex.RequesterID
		}
		review.ExchangeID = exchangeID
		review.AuthorID = actorID
		review.TargetID = targetID
		return tx.CreateReview(ctx, review)
	}); err != nil {
		return nil, wrapStoreError("create review", err)
	}
	return review, nil
}

func (s *BarterService) changeExchangeStatus(ctx context.Context, actorID int, exchangeID int, from string, to string, ownerOnly bool) error {
	return s.store.RunInTransaction(ctx, func(tx TransactionStore) error {
		ex, _, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ownerOnly && ex.OwnerID != actorID {
			return forbidden("only the service owner may update this exchange")
		}
		if !ownerOnly && ex.OwnerID != actorID && ex.RequesterID != actorID {
			return forbidden("only participants may update this exchange")
		}
		if ex.Status != from {
			return badRequest("invalid status: expected %s", from)
		}
		return tx.SetExchangeStatus(ctx, ex.ID, to)
	})
}

func (s *BarterService) exchangeAndService(ctx context.Context, store TransactionStore, exchangeID int) (*Exchange, *Service, error) {
	ex, err := store.GetExchange(ctx, exchangeID)
	if err != nil {
		return nil, nil, err
	}
	service, err := store.GetService(ctx, ex.ServiceID)
	if err != nil {
		return nil, nil, err
	}
	return ex, service, nil
}

func validateService(service *Service) error {
	service.Titre = strings.TrimSpace(service.Titre)
	service.Categorie = strings.TrimSpace(service.Categorie)
	if service.Titre == "" {
		return badRequest("title is required")
	}
	if !validCategories[service.Categorie] {
		return badRequest("invalid category")
	}
	if service.DureeMinutes <= 0 {
		return badRequest("duration must be positive")
	}
	if service.Credits <= 0 {
		return badRequest("credits must be positive")
	}
	return nil
}

func withTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 3*time.Second)
}

func wrapStoreError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", operation, err)
}

// GetUserSkills returns skills declared by a user.
func (s *BarterService) GetUserSkills(ctx context.Context, userID int) ([]Skill, error) {
	if _, err := s.store.GetUser(ctx, userID); err != nil {
		return nil, wrapStoreError("get user", err)
	}
	skills, err := s.store.GetUserSkills(ctx, userID)
	return skills, wrapStoreError("get user skills", err)
}

// ListUserReviews returns reviews received by a user.
func (s *BarterService) ListUserReviews(ctx context.Context, userID int) ([]Review, error) {
	if _, err := s.store.GetUser(ctx, userID); err != nil {
		return nil, wrapStoreError("get user", err)
	}
	reviews, err := s.store.ListReviewsForUser(ctx, userID)
	return reviews, wrapStoreError("list user reviews", err)
}

// GetUserStats returns a user's public statistics read model.
func (s *BarterService) GetUserStats(ctx context.Context, userID int) (*UserStats, error) {
	stats, err := s.store.UserStats(ctx, userID)
	return stats, wrapStoreError("calculate user statistics", err)
}

// Health checks whether the persistence adapter is available.
func (s *BarterService) Health(ctx context.Context) error {
	return s.store.Ping(ctx)
}
