package main

import (
	"context"
	"strings"
	"time"
)

const (
	StatusPending   = "pending"
	StatusAccepted  = "accepted"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
	StatusCompleted = "completed"
)

var validCategories = map[string]bool{
	"Informatique":  true,
	"Jardinage":     true,
	"Bricolage":     true,
	"Cuisine":       true,
	"Musique":       true,
	"Langues":       true,
	"Sport":         true,
	"Tutorat":       true,
	"Déménagement": true,
	"Photographie": true,
	"Animalier":     true,
	"Couture":       true,
	"Autre":         true,
}

type BarterService struct {
	store Store
}

func NewBarterService(store Store) *BarterService {
	return &BarterService{store: store}
}

func (s *BarterService) CreateUser(ctx context.Context, user *User) (*User, error) {
	if strings.TrimSpace(user.Pseudo) == "" {
		return nil, badRequest("pseudo obligatoire")
	}
	user.Pseudo = strings.TrimSpace(user.Pseudo)
	if err := s.store.RunTx(ctx, func(tx Store) error {
		if err := tx.CreateUser(ctx, user); err != nil {
			return err
		}
		return tx.AddCreditTransaction(ctx, &CreditTransaction{
			UserID:  user.ID,
			Montant: 10,
			Type:    "earn",
		})
	}); err != nil {
		return nil, err
	}
	return s.GetUser(ctx, user.ID)
}

func (s *BarterService) GetUser(ctx context.Context, id int) (*User, error) {
	user, err := s.store.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	skills, err := s.store.GetUserSkills(ctx, id)
	if err != nil {
		return nil, err
	}
	balance, err := s.store.CreditBalance(ctx, id)
	if err != nil {
		return nil, err
	}
	user.Skills = skills
	user.CreditBalance = balance
	return user, nil
}

func (s *BarterService) UpdateUser(ctx context.Context, actorID int, user *User) (*User, error) {
	if actorID != user.ID {
		return nil, forbidden("vous ne pouvez modifier que votre profil")
	}
	if strings.TrimSpace(user.Pseudo) == "" {
		return nil, badRequest("pseudo obligatoire")
	}
	user.Pseudo = strings.TrimSpace(user.Pseudo)
	if err := s.store.UpdateUser(ctx, user); err != nil {
		return nil, err
	}
	return s.GetUser(ctx, user.ID)
}

func (s *BarterService) ReplaceUserSkills(ctx context.Context, actorID int, userID int, skills []Skill) ([]Skill, error) {
	if actorID != userID {
		return nil, forbidden("vous ne pouvez modifier que vos compétences")
	}
	for i := range skills {
		skills[i].Nom = strings.TrimSpace(skills[i].Nom)
		skills[i].Niveau = strings.TrimSpace(skills[i].Niveau)
		if skills[i].Nom == "" || skills[i].Niveau == "" {
			return nil, badRequest("nom et niveau de compétence obligatoires")
		}
		if !validCategories[skills[i].Nom] {
			return nil, badRequest("catégorie de compétence invalide: %s", skills[i].Nom)
		}
	}
	if err := s.store.ReplaceUserSkills(ctx, userID, skills); err != nil {
		return nil, err
	}
	return s.store.GetUserSkills(ctx, userID)
}

func (s *BarterService) CreateService(ctx context.Context, actorID int, service *ServiceOffer) (*ServiceOffer, error) {
	service.ProviderID = actorID
	if err := validateService(service); err != nil {
		return nil, err
	}
	hasSkill, err := s.store.HasUserSkill(ctx, actorID, service.Categorie)
	if err != nil {
		return nil, err
	}
	if !hasSkill {
		return nil, badRequest("l'utilisateur ne possède pas la compétence %q", service.Categorie)
	}
	service.Actif = true
	if err := s.store.CreateService(ctx, service); err != nil {
		return nil, err
	}
	return s.store.GetService(ctx, service.ID)
}

func (s *BarterService) UpdateService(ctx context.Context, actorID int, service *ServiceOffer) (*ServiceOffer, error) {
	current, err := s.store.GetService(ctx, service.ID)
	if err != nil {
		return nil, err
	}
	if current.ProviderID != actorID {
		return nil, forbidden("vous ne pouvez modifier que vos annonces")
	}
	service.ProviderID = actorID
	if err := validateService(service); err != nil {
		return nil, err
	}
	hasSkill, err := s.store.HasUserSkill(ctx, actorID, service.Categorie)
	if err != nil {
		return nil, err
	}
	if !hasSkill {
		return nil, badRequest("l'utilisateur ne possède pas la compétence %q", service.Categorie)
	}
	if err := s.store.UpdateService(ctx, service); err != nil {
		return nil, err
	}
	return s.store.GetService(ctx, service.ID)
}

func (s *BarterService) DeleteService(ctx context.Context, actorID int, serviceID int) error {
	service, err := s.store.GetService(ctx, serviceID)
	if err != nil {
		return err
	}
	if service.ProviderID != actorID {
		return forbidden("vous ne pouvez supprimer que vos annonces")
	}
	return s.store.DeleteService(ctx, serviceID)
}

func (s *BarterService) CreateExchange(ctx context.Context, requesterID int, serviceID int) (*Exchange, error) {
	var created *Exchange
	err := s.store.RunTx(ctx, func(tx Store) error {
		service, err := tx.GetService(ctx, serviceID)
		if err != nil {
			return err
		}
		if !service.Actif {
			return badRequest("ce service n'est pas actif")
		}
		if service.ProviderID == requesterID {
			return badRequest("vous ne pouvez pas demander votre propre service")
		}
		balance, err := tx.CreditBalance(ctx, requesterID)
		if err != nil {
			return err
		}
		if balance < service.Credits {
			return badRequest("crédits insuffisants")
		}
		exists, err := tx.HasActiveExchangeForService(ctx, serviceID)
		if err != nil {
			return err
		}
		if exists {
			return conflict("ce service a déjà un échange en attente ou accepté")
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
		return nil, err
	}
	return created, nil
}

func (s *BarterService) AcceptExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunTx(ctx, func(tx Store) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.OwnerID != actorID {
			return forbidden("seul l'offreur peut accepter l'échange")
		}
		if ex.Status != StatusPending {
			return badRequest("seul un échange pending peut être accepté")
		}
		balance, err := tx.CreditBalance(ctx, ex.RequesterID)
		if err != nil {
			return err
		}
		if balance < service.Credits {
			return badRequest("crédits insuffisants")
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
		return nil, err
	}
	return s.store.GetExchange(ctx, exchangeID)
}

func (s *BarterService) RejectExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.changeExchangeStatus(ctx, actorID, exchangeID, StatusPending, StatusRejected, true); err != nil {
		return nil, err
	}
	return s.store.GetExchange(ctx, exchangeID)
}

func (s *BarterService) CompleteExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunTx(ctx, func(tx Store) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.RequesterID != actorID && ex.OwnerID != actorID {
			return forbidden("seuls les participants peuvent terminer l'échange")
		}
		if ex.Status != StatusAccepted {
			return badRequest("seul un échange accepted peut être terminé")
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
		return nil, err
	}
	return s.store.GetExchange(ctx, exchangeID)
}

func (s *BarterService) CancelExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunTx(ctx, func(tx Store) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.RequesterID != actorID && ex.OwnerID != actorID {
			return forbidden("seuls les participants peuvent annuler l'échange")
		}
		if ex.Status != StatusPending && ex.Status != StatusAccepted {
			return badRequest("seul un échange pending ou accepted peut être annulé")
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
		return nil, err
	}
	return s.store.GetExchange(ctx, exchangeID)
}

func (s *BarterService) CreateReview(ctx context.Context, actorID int, exchangeID int, review *Review) (*Review, error) {
	if review.Note < 1 || review.Note > 5 {
		return nil, badRequest("la note doit être comprise entre 1 et 5")
	}
	if err := s.store.RunTx(ctx, func(tx Store) error {
		ex, err := tx.GetExchange(ctx, exchangeID)
		if err != nil {
			return err
		}
		if ex.Status != StatusCompleted {
			return badRequest("l'échange doit être terminé pour être évalué")
		}
		if actorID != ex.RequesterID && actorID != ex.OwnerID {
			return forbidden("seuls les participants peuvent évaluer l'échange")
		}
		already, err := tx.HasReviewByAuthor(ctx, exchangeID, actorID)
		if err != nil {
			return err
		}
		if already {
			return badRequest("un avis a déjà été laissé pour cet échange")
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
		return nil, err
	}
	return review, nil
}

func (s *BarterService) changeExchangeStatus(ctx context.Context, actorID int, exchangeID int, from string, to string, ownerOnly bool) error {
	return s.store.RunTx(ctx, func(tx Store) error {
		ex, _, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ownerOnly && ex.OwnerID != actorID {
			return forbidden("seul l'offreur peut modifier cet échange")
		}
		if !ownerOnly && ex.OwnerID != actorID && ex.RequesterID != actorID {
			return forbidden("seuls les participants peuvent modifier cet échange")
		}
		if ex.Status != from {
			return badRequest("statut invalide: attendu %s", from)
		}
		return tx.SetExchangeStatus(ctx, ex.ID, to)
	})
}

func (s *BarterService) exchangeAndService(ctx context.Context, store Store, exchangeID int) (*Exchange, *ServiceOffer, error) {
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

func validateService(service *ServiceOffer) error {
	service.Titre = strings.TrimSpace(service.Titre)
	service.Categorie = strings.TrimSpace(service.Categorie)
	if service.Titre == "" {
		return badRequest("titre obligatoire")
	}
	if !validCategories[service.Categorie] {
		return badRequest("catégorie invalide")
	}
	if service.DureeMinutes <= 0 {
		return badRequest("durée invalide")
	}
	if service.Credits <= 0 {
		return badRequest("crédits invalides")
	}
	return nil
}

func withTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 3*time.Second)
}