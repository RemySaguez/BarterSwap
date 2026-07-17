package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

type queryer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// PostgresStore persiste les données BarterSwap dans PostgreSQL via database/sql.
type PostgresStore struct {
	db queryer
}

// NewPostgresStore crée un store PostgreSQL à partir d'une connexion database/sql.
func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// Ping vérifie que la connexion PostgreSQL est disponible.
func (s *PostgresStore) Ping(ctx context.Context) error {
	db, ok := s.db.(*sql.DB)
	if !ok {
		return nil
	}
	return db.PingContext(ctx)
}

func (s *PostgresStore) RunTx(ctx context.Context, fn func(Store) error) error {
	db, ok := s.db.(*sql.DB)
	if !ok {
		return fn(s)
	}
	const maxAttempts = 3
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return fmt.Errorf("démarrage de la transaction: %w", err)
		}
		txStore := &PostgresStore{db: tx}
		err = fn(txStore)
		if err != nil {
			_ = tx.Rollback()
		} else {
			err = tx.Commit()
		}
		if err == nil {
			return nil
		}
		if !isRetryablePostgresError(err) {
			return translatePostgresError(err)
		}
		lastErr = err
		if attempt < maxAttempts-1 {
			if err := waitForTransactionRetry(ctx, attempt); err != nil {
				return err
			}
		}
	}
	return conflictCause("opération concurrente, veuillez réessayer", lastErr)
}

func (s *PostgresStore) CreateUser(ctx context.Context, user *User) error {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO users (pseudo, bio, ville)
		VALUES ($1, $2, $3)
		RETURNING id, created_at
	`, user.Pseudo, user.Bio, user.Ville).Scan(&user.ID, &user.CreatedAt)
	return translatePostgresError(err)
}

func (s *PostgresStore) GetUser(ctx context.Context, id int) (*User, error) {
	user := &User{}
	err := s.db.QueryRowContext(ctx, `
		SELECT id, pseudo, bio, ville, created_at
		FROM users WHERE id = $1
	`, id).Scan(&user.ID, &user.Pseudo, &user.Bio, &user.Ville, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("utilisateur introuvable")
	}
	return user, err
}

func (s *PostgresStore) UpdateUser(ctx context.Context, user *User) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users SET pseudo = $1, bio = $2, ville = $3 WHERE id = $4
	`, user.Pseudo, user.Bio, user.Ville, user.ID)
	return checkRows(res, err, "utilisateur introuvable")
}

func (s *PostgresStore) ReplaceUserSkills(ctx context.Context, userID int, skills []Skill) error {
	if _, err := s.GetUser(ctx, userID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM user_skills WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for _, skill := range skills {
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO user_skills (user_id, nom, niveau) VALUES ($1, $2, $3)
		`, userID, skill.Nom, skill.Niveau); err != nil {
			return translatePostgresError(err)
		}
	}
	return nil
}

func (s *PostgresStore) GetUserSkills(ctx context.Context, userID int) ([]Skill, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT nom, niveau FROM user_skills WHERE user_id = $1 ORDER BY nom
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	skills := make([]Skill, 0)
	for rows.Next() {
		var skill Skill
		if err := rows.Scan(&skill.Nom, &skill.Niveau); err != nil {
			return nil, err
		}
		skills = append(skills, skill)
	}
	return skills, rows.Err()
}

func (s *PostgresStore) CreateService(ctx context.Context, service *ServiceOffer) error {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO services (provider_id, titre, description, categorie, duree_minutes, credits, ville, actif)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at
	`, service.ProviderID, service.Titre, service.Description, service.Categorie, service.DureeMinutes, service.Credits, service.Ville, service.Actif).
		Scan(&service.ID, &service.CreatedAt)
	return translatePostgresError(err)
}

func (s *PostgresStore) GetService(ctx context.Context, id int) (*ServiceOffer, error) {
	service := &ServiceOffer{}
	err := s.db.QueryRowContext(ctx, `
		SELECT id, provider_id, titre, description, categorie, duree_minutes, credits, ville, actif, created_at
		FROM services WHERE id = $1
	`, id).Scan(&service.ID, &service.ProviderID, &service.Titre, &service.Description, &service.Categorie, &service.DureeMinutes, &service.Credits, &service.Ville, &service.Actif, &service.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("service introuvable")
	}
	return service, err
}

func (s *PostgresStore) ListServices(ctx context.Context, filters ServiceFilters) ([]ServiceOffer, error) {
	args := []any{}
	clauses := []string{"actif = TRUE"}
	add := func(clause string, value any) {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf(clause, len(args)))
	}
	if filters.Categorie != "" {
		add("categorie = $%d", filters.Categorie)
	}
	if filters.Ville != "" {
		add("ville = $%d", filters.Ville)
	}
	if filters.Search != "" {
		add("(titre ILIKE '%%' || $%[1]d || '%%' OR description ILIKE '%%' || $%[1]d || '%%')", filters.Search)
	}
	query := `
		SELECT id, provider_id, titre, description, categorie, duree_minutes, credits, ville, actif, created_at
		FROM services WHERE ` + strings.Join(clauses, " AND ") + ` ORDER BY created_at DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	services := make([]ServiceOffer, 0)
	for rows.Next() {
		var service ServiceOffer
		if err := rows.Scan(&service.ID, &service.ProviderID, &service.Titre, &service.Description, &service.Categorie, &service.DureeMinutes, &service.Credits, &service.Ville, &service.Actif, &service.CreatedAt); err != nil {
			return nil, err
		}
		services = append(services, service)
	}
	return services, rows.Err()
}

func (s *PostgresStore) UpdateService(ctx context.Context, service *ServiceOffer) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE services
		SET titre = $1, description = $2, categorie = $3, duree_minutes = $4, credits = $5, ville = $6, actif = $7
		WHERE id = $8
	`, service.Titre, service.Description, service.Categorie, service.DureeMinutes, service.Credits, service.Ville, service.Actif, service.ID)
	return checkRows(res, err, "service introuvable")
}

func (s *PostgresStore) DeleteService(ctx context.Context, id int) error {
	res, err := s.db.ExecContext(ctx, `UPDATE services SET actif = FALSE WHERE id = $1`, id)
	return checkRows(res, err, "service introuvable")
}

func (s *PostgresStore) HasUserSkill(ctx context.Context, userID int, category string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM user_skills WHERE user_id = $1 AND nom = $2)
	`, userID, category).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) CreateExchange(ctx context.Context, exchange *Exchange) error {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO exchanges (service_id, requester_id, owner_id, status)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, exchange.ServiceID, exchange.RequesterID, exchange.OwnerID, exchange.Status).
		Scan(&exchange.ID, &exchange.CreatedAt, &exchange.UpdatedAt)
	return translatePostgresError(err)
}

func (s *PostgresStore) GetExchange(ctx context.Context, id int) (*Exchange, error) {
	exchange := &Exchange{}
	err := s.db.QueryRowContext(ctx, `
		SELECT id, service_id, requester_id, owner_id, status, created_at, updated_at
		FROM exchanges WHERE id = $1
	`, id).Scan(&exchange.ID, &exchange.ServiceID, &exchange.RequesterID, &exchange.OwnerID, &exchange.Status, &exchange.CreatedAt, &exchange.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("échange introuvable")
	}
	return exchange, err
}

func (s *PostgresStore) ListExchangesForUser(ctx context.Context, userID int, status string) ([]Exchange, error) {
	args := []any{userID}
	query := `
		SELECT id, service_id, requester_id, owner_id, status, created_at, updated_at
		FROM exchanges
		WHERE (requester_id = $1 OR owner_id = $1)`
	if status != "" {
		args = append(args, status)
		query += ` AND status = $2`
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	exchanges := make([]Exchange, 0)
	for rows.Next() {
		var exchange Exchange
		if err := rows.Scan(&exchange.ID, &exchange.ServiceID, &exchange.RequesterID, &exchange.OwnerID, &exchange.Status, &exchange.CreatedAt, &exchange.UpdatedAt); err != nil {
			return nil, err
		}
		exchanges = append(exchanges, exchange)
	}
	return exchanges, rows.Err()
}

func (s *PostgresStore) HasActiveExchangeForService(ctx context.Context, serviceID int) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM exchanges WHERE service_id = $1 AND status IN ('pending', 'accepted'))
	`, serviceID).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) SetExchangeStatus(ctx context.Context, id int, status string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE exchanges SET status = $1, updated_at = NOW() WHERE id = $2
	`, status, id)
	return checkRows(res, err, "échange introuvable")
}

func (s *PostgresStore) AddCreditTransaction(ctx context.Context, tx *CreditTransaction) error {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO credit_transactions (user_id, exchange_id, montant, type)
		VALUES ($1, NULLIF($2, 0), $3, $4)
		RETURNING id, created_at
	`, tx.UserID, tx.ExchangeID, tx.Montant, tx.Type).Scan(&tx.ID, &tx.CreatedAt)
	return translatePostgresError(err)
}

func (s *PostgresStore) CreditBalance(ctx context.Context, userID int) (int, error) {
	var balance int
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(montant), 0) FROM credit_transactions WHERE user_id = $1
	`, userID).Scan(&balance)
	return balance, err
}

func (s *PostgresStore) CreateReview(ctx context.Context, review *Review) error {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO reviews (exchange_id, author_id, target_id, note, commentaire)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`, review.ExchangeID, review.AuthorID, review.TargetID, review.Note, review.Commentaire).Scan(&review.ID, &review.CreatedAt)
	return translatePostgresError(err)
}

func (s *PostgresStore) ListReviewsForUser(ctx context.Context, userID int) ([]Review, error) {
	return s.listReviews(ctx, `target_id = $1`, userID)
}

func (s *PostgresStore) ListReviewsForService(ctx context.Context, serviceID int) ([]Review, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.exchange_id, r.author_id, r.target_id, r.note, r.commentaire, r.created_at
		FROM reviews r
		JOIN exchanges e ON e.id = r.exchange_id
		WHERE e.service_id = $1
		ORDER BY r.created_at DESC
	`, serviceID)
	return scanReviews(rows, err)
}

func (s *PostgresStore) HasReviewByAuthor(ctx context.Context, exchangeID int, authorID int) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM reviews WHERE exchange_id = $1 AND author_id = $2)
	`, exchangeID, authorID).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) UserStats(ctx context.Context, userID int) (*UserStats, error) {
	stats := &UserStats{UserID: userID}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM services WHERE provider_id = $1 AND actif = TRUE
	`, userID).Scan(&stats.ServicesActifs); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM exchanges
		WHERE status = 'completed' AND (requester_id = $1 OR owner_id = $1)
	`, userID).Scan(&stats.EchangesCompletes); err != nil {
		return nil, err
	}
	balance, err := s.CreditBalance(ctx, userID)
	if err != nil {
		return nil, err
	}
	stats.CreditBalance = balance
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(AVG(note), 0), COUNT(*) FROM reviews WHERE target_id = $1
	`, userID).Scan(&stats.NoteMoyenne, &stats.NbAvis); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE
				WHEN ct.type = 'earn' AND ct.exchange_id IS NOT NULL AND e.status = 'completed'
				THEN ct.montant ELSE 0 END), 0),
			COALESCE(SUM(CASE
				WHEN ct.type = 'spend' AND e.status = 'completed'
				THEN -ct.montant ELSE 0 END), 0)
		FROM credit_transactions ct
		LEFT JOIN exchanges e ON e.id = ct.exchange_id
		WHERE ct.user_id = $1
	`, userID).Scan(&stats.TotalGagne, &stats.TotalDepense); err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *PostgresStore) listReviews(ctx context.Context, where string, arg any) ([]Review, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, exchange_id, author_id, target_id, note, commentaire, created_at
		FROM reviews WHERE `+where+` ORDER BY created_at DESC
	`, arg)
	return scanReviews(rows, err)
}

func scanReviews(rows *sql.Rows, err error) ([]Review, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reviews := make([]Review, 0)
	for rows.Next() {
		var review Review
		if err := rows.Scan(&review.ID, &review.ExchangeID, &review.AuthorID, &review.TargetID, &review.Note, &review.Commentaire, &review.CreatedAt); err != nil {
			return nil, err
		}
		reviews = append(reviews, review)
	}
	return reviews, rows.Err()
}

func checkRows(res sql.Result, err error, missing string) error {
	if err != nil {
		return translatePostgresError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound(missing)
	}
	return nil
}

func isRetryablePostgresError(err error) bool {
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return false
	}
	return string(pqErr.Code) == "40001" || string(pqErr.Code) == "40P01"
}

func waitForTransactionRetry(ctx context.Context, attempt int) error {
	timer := time.NewTimer(time.Duration(attempt+1) * 20 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("transaction annulée: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func translatePostgresError(err error) error {
	if err == nil || errors.Is(err, ErrBadRequest) || errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) {
		return err
	}
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return err
	}
	switch string(pqErr.Code) {
	case "23505":
		switch pqErr.Constraint {
		case "one_active_exchange_per_service":
			return conflictCause("ce service a déjà un échange en attente ou accepté", err)
		case "user_skills_pkey":
			return badRequestCause("une compétence ne peut apparaître qu'une seule fois", err)
		case "reviews_exchange_id_author_id_key":
			return badRequestCause("un avis a déjà été laissé pour cet échange", err)
		case "one_credit_action_per_exchange":
			return conflictCause("cette transition d'échange a déjà été appliquée", err)
		default:
			return conflictCause("une ressource identique existe déjà", err)
		}
	case "23503":
		return badRequestCause("une ressource référencée n'existe pas", err)
	case "23514":
		return badRequestCause("une valeur ne respecte pas les règles métier", err)
	default:
		return err
	}
}
