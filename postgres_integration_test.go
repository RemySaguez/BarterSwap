package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("BARTERSWAP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BARTERSWAP_TEST_DATABASE_URL non défini")
	}

	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatalf("BARTERSWAP_TEST_DATABASE_URL doit être une URL PostgreSQL: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("ouvrir PostgreSQL: %v", err)
	}
	defer adminDB.Close()
	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatalf("joindre PostgreSQL: %v", err)
	}

	schemaName := fmt.Sprintf("barterswap_test_%d", time.Now().UnixNano())
	quotedSchema := pq.QuoteIdentifier(schemaName)
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatalf("créer le schéma de test: %v", err)
	}
	defer func() {
		if _, err := adminDB.ExecContext(context.Background(), "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("supprimer le schéma de test: %v", err)
		}
	}()

	query := parsed.Query()
	query.Set("search_path", schemaName)
	parsed.RawQuery = query.Encode()
	testDB, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatalf("ouvrir la base de test: %v", err)
	}
	defer testDB.Close()

	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatalf("lire schema.sql: %v", err)
	}
	if _, err := testDB.ExecContext(ctx, string(schema)); err != nil {
		t.Fatalf("initialiser le schéma: %v", err)
	}

	svc := NewBarterService(NewPostgresStore(testDB))
	owner, err := svc.CreateUser(ctx, &User{Pseudo: "owner"})
	if err != nil {
		t.Fatalf("créer l'offreur: %v", err)
	}
	requester, err := svc.CreateUser(ctx, &User{Pseudo: "requester"})
	if err != nil {
		t.Fatalf("créer le demandeur: %v", err)
	}
	if _, err := svc.ReplaceUserSkills(ctx, owner.ID, owner.ID, []Skill{{Nom: "Jardinage", Niveau: "expert"}}); err != nil {
		t.Fatalf("définir les compétences: %v", err)
	}
	offer, err := svc.CreateService(ctx, owner.ID, &ServiceOffer{
		Titre: "Taille de haie", Categorie: "Jardinage", DureeMinutes: 60, Credits: 4,
	})
	if err != nil {
		t.Fatalf("créer le service: %v", err)
	}

	completed := completeExchangeForTest(t, ctx, svc, owner.ID, requester.ID, offer.ID)
	if _, err := svc.CreateReview(ctx, requester.ID, completed.ID, &Review{Note: 5}); err != nil {
		t.Fatalf("créer l'avis: %v", err)
	}

	cancelled, err := svc.CreateExchange(ctx, requester.ID, offer.ID)
	if err != nil {
		t.Fatalf("créer l'échange annulé: %v", err)
	}
	if _, err := svc.AcceptExchange(ctx, owner.ID, cancelled.ID); err != nil {
		t.Fatalf("accepter l'échange annulé: %v", err)
	}
	if _, err := svc.CancelExchange(ctx, requester.ID, cancelled.ID); err != nil {
		t.Fatalf("annuler l'échange: %v", err)
	}
	assertIntegrationStats(t, ctx, svc, owner.ID, requester.ID, 4)

	concurrent, err := svc.CreateExchange(ctx, requester.ID, offer.ID)
	if err != nil {
		t.Fatalf("créer l'échange concurrent: %v", err)
	}
	if _, err := svc.AcceptExchange(ctx, owner.ID, concurrent.ID); err != nil {
		t.Fatalf("accepter l'échange concurrent: %v", err)
	}
	errorsCh := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := svc.CompleteExchange(context.Background(), requester.ID, concurrent.ID)
			errorsCh <- err
		}()
	}
	var successes int
	for range 2 {
		err := <-errorsCh
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, ErrBadRequest) && !errors.Is(err, ErrConflict) {
			t.Fatalf("erreur concurrente non traduite: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("une seule finalisation attendue, succès=%d", successes)
	}
	assertIntegrationStats(t, context.Background(), svc, owner.ID, requester.ID, 8)
}

func completeExchangeForTest(t *testing.T, ctx context.Context, svc *BarterService, ownerID, requesterID, serviceID int) *Exchange {
	t.Helper()
	exchange, err := svc.CreateExchange(ctx, requesterID, serviceID)
	if err != nil {
		t.Fatalf("créer l'échange: %v", err)
	}
	if _, err := svc.AcceptExchange(ctx, ownerID, exchange.ID); err != nil {
		t.Fatalf("accepter l'échange: %v", err)
	}
	completed, err := svc.CompleteExchange(ctx, requesterID, exchange.ID)
	if err != nil {
		t.Fatalf("terminer l'échange: %v", err)
	}
	return completed
}

func assertIntegrationStats(t *testing.T, ctx context.Context, svc *BarterService, ownerID, requesterID, expected int) {
	t.Helper()
	ownerStats, err := svc.GetUserStats(ctx, ownerID)
	if err != nil {
		t.Fatalf("stats offreur: %v", err)
	}
	requesterStats, err := svc.GetUserStats(ctx, requesterID)
	if err != nil {
		t.Fatalf("stats demandeur: %v", err)
	}
	if ownerStats.TotalGagne != expected || requesterStats.TotalDepense != expected {
		t.Fatalf("totaux incohérents: gagné=%d dépensé=%d attendu=%d", ownerStats.TotalGagne, requesterStats.TotalDepense, expected)
	}
}
