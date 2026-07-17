package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	// StatusPending indique une demande d'échange en attente de réponse.
	StatusPending = "pending"
	// StatusAccepted indique un échange accepté dont les crédits sont bloqués.
	StatusAccepted = "accepted"
	// StatusRejected indique une demande refusée par l'offreur.
	StatusRejected = "rejected"
	// StatusCancelled indique un échange annulé par l'un des participants.
	StatusCancelled = "cancelled"
	// StatusCompleted indique un échange terminé et crédité.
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

// BarterService applique les règles métier des utilisateurs, services, échanges et avis.
type BarterService struct {
	store Store
}

// NewBarterService crée un service métier branché sur le store fourni.
func NewBarterService(store Store) *BarterService {
	return &BarterService{store: store}
}

// CreateUser crée un compte et attribue 10 crédits de bienvenue.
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
		return nil, wrapStoreError("création de l'utilisateur", err)
	}
	return s.GetUser(ctx, user.ID)
}

// GetUser retourne le profil public d'un utilisateur avec ses compétences et son solde.
func (s *BarterService) GetUser(ctx context.Context, id int) (*User, error) {
	user, err := s.store.GetUser(ctx, id)
	if err != nil {
		return nil, wrapStoreError("lecture de l'utilisateur", err)
	}
	skills, err := s.store.GetUserSkills(ctx, id)
	if err != nil {
		return nil, wrapStoreError("lecture des compétences", err)
	}
	balance, err := s.store.CreditBalance(ctx, id)
	if err != nil {
		return nil, wrapStoreError("calcul du solde", err)
	}
	user.Skills = skills
	user.CreditBalance = balance
	return user, nil
}

// UpdateUser met à jour le profil de l'utilisateur authentifié.
func (s *BarterService) UpdateUser(ctx context.Context, actorID int, user *User) (*User, error) {
	if actorID != user.ID {
		return nil, forbidden("vous ne pouvez modifier que votre profil")
	}
	if strings.TrimSpace(user.Pseudo) == "" {
		return nil, badRequest("pseudo obligatoire")
	}
	user.Pseudo = strings.TrimSpace(user.Pseudo)
	if err := s.store.UpdateUser(ctx, user); err != nil {
		return nil, wrapStoreError("mise à jour de l'utilisateur", err)
	}
	return s.GetUser(ctx, user.ID)
}

// ReplaceUserSkills remplace l'ensemble des compétences d'un utilisateur.
func (s *BarterService) ReplaceUserSkills(ctx context.Context, actorID int, userID int, skills []Skill) ([]Skill, error) {
	if actorID != userID {
		return nil, forbidden("vous ne pouvez modifier que vos compétences")
	}
	seen := make(map[string]bool, len(skills))
	for i := range skills {
		skills[i].Nom = strings.TrimSpace(skills[i].Nom)
		skills[i].Niveau = strings.TrimSpace(skills[i].Niveau)
		if skills[i].Nom == "" || skills[i].Niveau == "" {
			return nil, badRequest("nom et niveau de compétence obligatoires")
		}
		if !validCategories[skills[i].Nom] {
			return nil, badRequest("catégorie de compétence invalide: %s", skills[i].Nom)
		}
		if !validLevels[skills[i].Niveau] {
			return nil, badRequest("niveau de compétence invalide: %s", skills[i].Niveau)
		}
		if seen[skills[i].Nom] {
			return nil, badRequest("compétence dupliquée: %s", skills[i].Nom)
		}
		seen[skills[i].Nom] = true
	}
	if err := s.store.RunTx(ctx, func(tx Store) error {
		return tx.ReplaceUserSkills(ctx, userID, skills)
	}); err != nil {
		return nil, wrapStoreError("remplacement des compétences", err)
	}
	updated, err := s.store.GetUserSkills(ctx, userID)
	return updated, wrapStoreError("lecture des compétences", err)
}

// ListServices retourne les annonces actives filtrées côté serveur.
func (s *BarterService) ListServices(ctx context.Context, filters ServiceFilters) ([]ServiceOffer, error) {
	filters.Categorie = strings.TrimSpace(filters.Categorie)
	filters.Ville = strings.TrimSpace(filters.Ville)
	filters.Search = strings.TrimSpace(filters.Search)
	if filters.Categorie != "" && !validCategories[filters.Categorie] {
		return nil, badRequest("catégorie invalide")
	}
	services, err := s.store.ListServices(ctx, filters)
	return services, wrapStoreError("lecture des services", err)
}

// GetService retourne le détail d'une annonce de service.
func (s *BarterService) GetService(ctx context.Context, serviceID int) (*ServiceOffer, error) {
	service, err := s.store.GetService(ctx, serviceID)
	return service, wrapStoreError("lecture du service", err)
}

// ListServiceReviews retourne les avis associés à un service.
func (s *BarterService) ListServiceReviews(ctx context.Context, serviceID int) ([]Review, error) {
	if _, err := s.store.GetService(ctx, serviceID); err != nil {
		return nil, wrapStoreError("lecture du service", err)
	}
	reviews, err := s.store.ListReviewsForService(ctx, serviceID)
	return reviews, wrapStoreError("lecture des avis du service", err)
}

// CreateService publie une annonce liée à une compétence possédée par l'utilisateur.
func (s *BarterService) CreateService(ctx context.Context, actorID int, service *ServiceOffer) (*ServiceOffer, error) {
	service.ProviderID = actorID
	if _, err := s.store.GetUser(ctx, actorID); err != nil {
		return nil, wrapStoreError("lecture de l'utilisateur", err)
	}
	if err := validateService(service); err != nil {
		return nil, err
	}
	hasSkill, err := s.store.HasUserSkill(ctx, actorID, service.Categorie)
	if err != nil {
		return nil, wrapStoreError("vérification de la compétence", err)
	}
	if !hasSkill {
		return nil, badRequest("l'utilisateur ne possède pas la compétence %q", service.Categorie)
	}
	service.Actif = true
	if err := s.store.CreateService(ctx, service); err != nil {
		return nil, wrapStoreError("création du service", err)
	}
	return s.GetService(ctx, service.ID)
}

// UpdateService modifie une annonce appartenant à l'utilisateur authentifié.
func (s *BarterService) UpdateService(ctx context.Context, actorID int, service *ServiceOffer) (*ServiceOffer, error) {
	current, err := s.store.GetService(ctx, service.ID)
	if err != nil {
		return nil, wrapStoreError("lecture du service", err)
	}
	if current.ProviderID != actorID {
		return nil, forbidden("vous ne pouvez modifier que vos annonces")
	}
	reserved, err := s.store.HasActiveExchangeForService(ctx, service.ID)
	if err != nil {
		return nil, wrapStoreError("vérification des réservations", err)
	}
	if reserved {
		return nil, conflict("une annonce réservée ne peut pas être modifiée")
	}
	service.ProviderID = actorID
	if err := validateService(service); err != nil {
		return nil, err
	}
	hasSkill, err := s.store.HasUserSkill(ctx, actorID, service.Categorie)
	if err != nil {
		return nil, wrapStoreError("vérification de la compétence", err)
	}
	if !hasSkill {
		return nil, badRequest("l'utilisateur ne possède pas la compétence %q", service.Categorie)
	}
	if err := s.store.UpdateService(ctx, service); err != nil {
		return nil, wrapStoreError("mise à jour du service", err)
	}
	return s.GetService(ctx, service.ID)
}

// DeleteService désactive une annonce appartenant à l'utilisateur authentifié.
func (s *BarterService) DeleteService(ctx context.Context, actorID int, serviceID int) error {
	service, err := s.store.GetService(ctx, serviceID)
	if err != nil {
		return wrapStoreError("lecture du service", err)
	}
	if service.ProviderID != actorID {
		return forbidden("vous ne pouvez supprimer que vos annonces")
	}
	reserved, err := s.store.HasActiveExchangeForService(ctx, serviceID)
	if err != nil {
		return wrapStoreError("vérification des réservations", err)
	}
	if reserved {
		return conflict("une annonce réservée ne peut pas être supprimée")
	}
	return wrapStoreError("suppression du service", s.store.DeleteService(ctx, serviceID))
}

// ListExchanges retourne les échanges envoyés et reçus par l'utilisateur authentifié.
func (s *BarterService) ListExchanges(ctx context.Context, actorID int, status string) ([]Exchange, error) {
	if _, err := s.store.GetUser(ctx, actorID); err != nil {
		return nil, wrapStoreError("lecture de l'utilisateur", err)
	}
	status = strings.TrimSpace(status)
	if status != "" && !validStatuses[status] {
		return nil, badRequest("statut d'échange invalide")
	}
	exchanges, err := s.store.ListExchangesForUser(ctx, actorID, status)
	return exchanges, wrapStoreError("lecture des échanges", err)
}

// GetExchange retourne un échange visible uniquement par ses participants.
func (s *BarterService) GetExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	exchange, err := s.store.GetExchange(ctx, exchangeID)
	if err != nil {
		return nil, wrapStoreError("lecture de l'échange", err)
	}
	if exchange.RequesterID != actorID && exchange.OwnerID != actorID {
		return nil, forbidden("seuls les participants peuvent consulter l'échange")
	}
	return exchange, nil
}

// CreateExchange crée une demande d'échange sur un service actif.
func (s *BarterService) CreateExchange(ctx context.Context, requesterID int, serviceID int) (*Exchange, error) {
	var created *Exchange
	err := s.store.RunTx(ctx, func(tx Store) error {
		if _, err := tx.GetUser(ctx, requesterID); err != nil {
			return err
		}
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
		return nil, wrapStoreError("création de l'échange", err)
	}
	return created, nil
}

// AcceptExchange accepte une demande et bloque les crédits du demandeur.
func (s *BarterService) AcceptExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.store.RunTx(ctx, func(tx Store) error {
		ex, service, err := s.exchangeAndService(ctx, tx, exchangeID)
		if err != nil {
			return err
		}
		if ex.OwnerID != actorID {
			return forbidden("seul l'offreur peut accepter l'échange")
		}
		if !service.Actif {
			return badRequest("ce service n'est plus actif")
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
		return nil, wrapStoreError("acceptation de l'échange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// RejectExchange refuse une demande d'échange en attente.
func (s *BarterService) RejectExchange(ctx context.Context, actorID int, exchangeID int) (*Exchange, error) {
	if err := s.changeExchangeStatus(ctx, actorID, exchangeID, StatusPending, StatusRejected, true); err != nil {
		return nil, wrapStoreError("refus de l'échange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// CompleteExchange termine un échange accepté et crédite l'offreur.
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
		return nil, wrapStoreError("finalisation de l'échange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// CancelExchange annule un échange pending ou accepted et rembourse les crédits bloqués.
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
		return nil, wrapStoreError("annulation de l'échange", err)
	}
	return s.GetExchange(ctx, actorID, exchangeID)
}

// CreateReview enregistre un avis unique sur un échange terminé.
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
		return nil, wrapStoreError("création de l'avis", err)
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

func wrapStoreError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", operation, err)
}

// GetUserSkills retourne les compétences déclarées par un utilisateur.
func (s *BarterService) GetUserSkills(ctx context.Context, userID int) ([]Skill, error) {
	if _, err := s.store.GetUser(ctx, userID); err != nil {
		return nil, wrapStoreError("lecture de l'utilisateur", err)
	}
	skills, err := s.store.GetUserSkills(ctx, userID)
	return skills, wrapStoreError("lecture des compétences", err)
}

// ListUserReviews retourne les avis reçus par un utilisateur.
func (s *BarterService) ListUserReviews(ctx context.Context, userID int) ([]Review, error) {
	if _, err := s.store.GetUser(ctx, userID); err != nil {
		return nil, wrapStoreError("lecture de l'utilisateur", err)
	}
	reviews, err := s.store.ListReviewsForUser(ctx, userID)
	return reviews, wrapStoreError("lecture des avis utilisateur", err)
}

// GetUserStats calcule les statistiques publiques d'un utilisateur.
func (s *BarterService) GetUserStats(ctx context.Context, userID int) (*UserStats, error) {
	stats, err := s.store.UserStats(ctx, userID)
	return stats, wrapStoreError("calcul des statistiques", err)
}

// Health vérifie que le stockage répond correctement.
func (s *BarterService) Health(ctx context.Context) error {
	return s.store.Ping(ctx)
}
