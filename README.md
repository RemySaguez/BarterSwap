# BarterSwap — API d'échange de compétences

BarterSwap est une API REST en Go pour échanger des compétences entre particuliers avec un système de crédits-temps. Un compte reçoit 10 crédits de bienvenue, un service accepté bloque les crédits du demandeur, puis l'échange terminé crédite l'offreur.

## Installation

```bash
git clone <url-du-depot>
cd BarterSwap
go mod tidy
```

## Prérequis

- Docker Desktop, Docker Engine ou Podman avec Docker Compose
- Go 1.22+ et PostgreSQL seulement si vous voulez lancer sans Docker
- Driver autorisé : `github.com/lib/pq`

## Lancement avec Docker

```bash
docker compose up --build
```

Si le port PostgreSQL `5432` est déjà occupé, choisissez-en un autre pour l'hôte :

```bash
POSTGRES_PORT=5433 docker compose up --build
```

Cette commande lance :

- PostgreSQL sur `localhost:5432`
- l'API sur `http://localhost:8080`
- l'initialisation automatique du schéma via `schema.sql`

Pour arrêter :

```bash
docker compose down
```

Pour supprimer aussi les données de la base :

```bash
docker compose down -v
```

## Lancement sans Docker

```bash
createdb barterswap
psql barterswap < schema.sql
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/barterswap?sslmode=disable'
go mod download
go run .
```

Par défaut, l'API écoute sur `:8080`. La variable `ADDR` permet de changer le port.

## Authentification

Les routes qui modifient des données ou consultent les échanges utilisent un header simple :

```http
X-User-ID: 1
```

## Endpoints

| Méthode | Path | Description |
| --- | --- | --- |
| POST | `/api/users` | Créer un compte avec 10 crédits de bienvenue |
| GET | `/api/users/{id}` | Profil public d'un utilisateur |
| PUT | `/api/users/{id}` | Modifier son profil |
| GET | `/api/users/{id}/skills` | Compétences d'un utilisateur |
| PUT | `/api/users/{id}/skills` | Remplacer ses compétences |
| GET | `/api/users/{id}/reviews` | Avis reçus par un utilisateur |
| GET | `/api/users/{id}/stats` | Statistiques d'un utilisateur |
| GET | `/api/services` | Liste des services actifs |
| GET | `/api/services?categorie={cat}` | Filtrer par catégorie |
| GET | `/api/services?ville={ville}` | Filtrer par ville |
| GET | `/api/services?search={mot}` | Recherche textuelle côté serveur |
| POST | `/api/services` | Créer une annonce |
| GET | `/api/services/{id}` | Détail d'un service |
| PUT | `/api/services/{id}` | Modifier son annonce |
| DELETE | `/api/services/{id}` | Désactiver son annonce |
| GET | `/api/services/{id}/reviews` | Avis liés à un service |
| POST | `/api/exchanges` | Créer une demande d'échange |
| GET | `/api/exchanges` | Lister ses échanges reçus et envoyés |
| GET | `/api/exchanges?status={status}` | Filtrer ses échanges par statut |
| GET | `/api/exchanges/{id}` | Détail d'un échange |
| PUT | `/api/exchanges/{id}/accept` | Accepter une demande |
| PUT | `/api/exchanges/{id}/reject` | Refuser une demande |
| PUT | `/api/exchanges/{id}/complete` | Marquer un échange comme terminé |
| PUT | `/api/exchanges/{id}/cancel` | Annuler un échange |
| POST | `/api/exchanges/{id}/review` | Donner un avis sur un échange terminé |

Catégories valides : `Informatique`, `Jardinage`, `Bricolage`, `Cuisine`, `Musique`, `Langues`, `Sport`, `Tutorat`, `Déménagement`, `Photographie`, `Animalier`, `Couture`, `Autre`.

Niveaux valides : `débutant`, `intermédiaire`, `expert`. Une compétence ne peut apparaître qu'une fois dans un même remplacement.

## Exemples curl

Une collection Postman complète est disponible dans `BarterSwap.postman_collection.json`.
Importez-la dans Postman, lancez `docker compose up --build`, puis exécutez les requêtes dans l'ordre.

Créer deux utilisateurs :

```bash
curl -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"pseudo":"alice","ville":"Lyon","bio":"Aime apprendre"}'

curl -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"pseudo":"bob","ville":"Lyon"}'
```

Définir une compétence puis publier un service :

```bash
curl -X PUT http://localhost:8080/api/users/1/skills \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 1' \
  -d '[{"nom":"Jardinage","niveau":"expert"}]'

curl -X POST http://localhost:8080/api/services \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 1' \
  -d '{"titre":"Taille de haie","description":"Aide pour petit jardin","categorie":"Jardinage","duree_minutes":60,"credits":3,"ville":"Lyon"}'
```

Demander puis accepter un échange :

```bash
curl -X POST http://localhost:8080/api/exchanges \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 2' \
  -d '{"service_id":1}'

curl -X PUT http://localhost:8080/api/exchanges/1/accept \
  -H 'X-User-ID: 1'
```

Terminer l'échange et laisser un avis :

```bash
curl -X PUT http://localhost:8080/api/exchanges/1/complete \
  -H 'X-User-ID: 2'

curl -X POST http://localhost:8080/api/exchanges/1/review \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 2' \
  -d '{"note":5,"commentaire":"Très bon échange"}'
```

## Règles métier principales

- Un utilisateur ne peut pas demander son propre service.
- Un service ne peut avoir qu'un échange `pending` ou `accepted` à la fois.
- Le demandeur doit avoir assez de crédits au moment de la demande et de l'acceptation.
- À l'acceptation, les crédits sont débités du demandeur.
- À la complétion, les crédits sont crédités à l'offreur.
- À l'annulation d'un échange accepté, les crédits sont remboursés au demandeur.
- Un avis n'est possible que sur un échange `completed`.
- Un utilisateur ne peut laisser qu'un seul avis par échange.
- Seuls les participants peuvent consulter le détail d'un échange.
- Une annonce réservée ne peut être ni modifiée ni supprimée.
- `total_gagne` et `total_depense` ne comptent que les échanges terminés ; les crédits de bienvenue et les remboursements en sont exclus.

## Architecture

Tout le code est dans un seul package Go, avec séparation par fichiers :

- `models.go` : structures JSON.
- `errors.go` : erreurs idiomatiques et wrapping.
- `service.go` : logique métier.
- `store.go` : contrat de stockage.
- `postgres_store.go` : implémentation `database/sql`.
- `handlers.go` : exposition HTTP, middlewares, auth `X-User-ID`.
- `main.go` : démarrage serveur.
- `service_test.go` : tests unitaires et tests API avec `httptest`.

## Tests

Avec Docker, sans installer Go localement :

```bash
docker compose run --rm go test ./...
docker compose run --rm go test -cover ./...
docker compose run --rm go test -race ./...
docker compose run --rm go vet ./...
```

En local :

```bash
go test ./...
go test -cover ./...
go test -race ./...
go vet ./...
```

Les tests utilisent un stockage mémoire interne au fichier de test pour vérifier les règles métier sans dépendre d'une base PostgreSQL locale.

Un test d'intégration PostgreSQL isolé dans son propre schéma est également disponible. Il s'active avec une base de test dédiée :

```bash
BARTERSWAP_TEST_DATABASE_URL='postgres://barterswap:barterswap@localhost:5432/barterswap?sslmode=disable' go test -run TestPostgresIntegration -v
```
