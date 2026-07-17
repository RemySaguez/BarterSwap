# BarterSwap — Skill Exchange API

BarterSwap is a Go REST API for exchanging skills through time credits rather than money. Each new account receives 10 welcome credits. Credits are reserved when an exchange is accepted, transferred when it is completed, and returned only when an accepted exchange is cancelled.

## Requirements

- Docker Desktop, Docker Engine, or Podman with Docker Compose
- Go 1.22+ and PostgreSQL only when running without containers
- `github.com/lib/pq`, the only external Go dependency allowed by the assignment

## Installation

```bash
git clone <repository-url>
cd barterswap
go mod tidy
```

## Run with Docker

```bash
docker compose up --build
```

This starts PostgreSQL on `localhost:5432`, initializes it with `schema.sql`, and exposes the API on `http://localhost:8080`. Use another host port if `5432` is already occupied:

```bash
POSTGRES_PORT=5433 docker compose up --build
```

Stop the stack with `docker compose down`. Add `-v` to remove the database volume as well.

## Run without Docker

```bash
createdb barterswap
psql barterswap < schema.sql
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/barterswap?sslmode=disable'
go mod download
go run .
```

The API listens on `:8080` by default. Set `ADDR` to use another address.

## Authentication

Protected routes use the simple header required by the assignment:

```http
X-User-ID: 1
```

There is no JWT or external authentication package.

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| GET | `/health` | Check API and database availability |
| POST | `/api/users` | Create an account with 10 welcome credits |
| GET | `/api/users/{id}` | Get a public user profile |
| PUT | `/api/users/{id}` | Update the authenticated user's profile |
| GET | `/api/users/{id}/skills` | List a user's skills |
| PUT | `/api/users/{id}/skills` | Replace all skills owned by the authenticated user |
| GET | `/api/users/{id}/reviews` | List reviews received by a user |
| GET | `/api/users/{id}/stats` | Get a user's statistics |
| GET | `/api/services` | List active service offers |
| GET | `/api/services?categorie={category}` | Filter offers by category |
| GET | `/api/services?ville={city}` | Filter offers by city |
| GET | `/api/services?search={term}` | Search offers on the server |
| POST | `/api/services` | Create a service offer |
| GET | `/api/services/{id}` | Get a service offer |
| PUT | `/api/services/{id}` | Replace a service offer |
| DELETE | `/api/services/{id}` | Deactivate a service offer |
| GET | `/api/services/{id}/reviews` | List reviews linked to a service |
| POST | `/api/exchanges` | Request an exchange |
| GET | `/api/exchanges` | List exchanges sent or received by the authenticated user |
| GET | `/api/exchanges?status={status}` | Filter the authenticated user's exchanges by status |
| GET | `/api/exchanges/{id}` | Get an exchange visible to its participants |
| PUT | `/api/exchanges/{id}/accept` | Accept a pending exchange and reserve credits |
| PUT | `/api/exchanges/{id}/reject` | Reject a pending exchange without creating a refund |
| PUT | `/api/exchanges/{id}/complete` | Complete an accepted exchange and pay the owner |
| PUT | `/api/exchanges/{id}/cancel` | Cancel a pending or accepted exchange |
| POST | `/api/exchanges/{id}/review` | Review a completed exchange |

All state replacements and transitions use `PUT`, as required. `PATCH` is deliberately unsupported.

The assignment fixes the JSON field names, service categories, and skill levels. The public contract therefore retains keys such as `pseudo`, `ville`, `nom`, `niveau`, `titre`, and `montant`. Valid categories are `Informatique`, `Jardinage`, `Bricolage`, `Cuisine`, `Musique`, `Langues`, `Sport`, `Tutorat`, `Déménagement`, `Photographie`, `Animalier`, `Couture`, and `Autre`. Valid levels are `débutant`, `intermédiaire`, and `expert`.

Interactive OpenAPI documentation is available at `http://localhost:8080/docs`; the source specification is exposed at `http://localhost:8080/openapi.yaml`.

## Complete curl examples

The examples assume a new database, so Alice is user `1`, Bob is user `2`, the service is `1`, and the exchange is `1`.

### 1. Create two users

```bash
curl -i -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"pseudo":"alice","ville":"Lyon","bio":"Happy to share practical skills"}'

curl -i -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"pseudo":"bob","ville":"Lyon"}'
```

### 2. Declare a skill and publish a service

```bash
curl -i -X PUT http://localhost:8080/api/users/1/skills \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 1' \
  -d '[{"nom":"Jardinage","niveau":"expert"}]'

curl -i -X POST http://localhost:8080/api/services \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 1' \
  -d '{"titre":"Hedge trimming","description":"Help with a small garden","categorie":"Jardinage","duree_minutes":60,"credits":3,"ville":"Lyon"}'
```

### 3. Request and accept an exchange

```bash
curl -i -X POST http://localhost:8080/api/exchanges \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 2' \
  -d '{"service_id":1}'

curl -i -X PUT http://localhost:8080/api/exchanges/1/accept \
  -H 'X-User-ID: 1'
```

### 4. Complete and review the exchange

```bash
curl -i -X PUT http://localhost:8080/api/exchanges/1/complete \
  -H 'X-User-ID: 2'

curl -i -X POST http://localhost:8080/api/exchanges/1/review \
  -H 'Content-Type: application/json' \
  -H 'X-User-ID: 2' \
  -d '{"note":5,"commentaire":"Excellent exchange"}'
```

A complete Postman collection is also available in `BarterSwap.postman_collection.json`.

## Business rules

- A user cannot request their own service.
- A service can have at most one `pending` or `accepted` exchange at a time.
- The requester must have enough credits both when requesting and when the owner accepts.
- Acceptance and the requester debit are committed in the same serializable database transaction.
- Completion and the owner credit are committed in the same serializable database transaction.
- Rejection applies only to a `pending` exchange, so it creates no refund: no credits have been reserved yet.
- Cancelling an `accepted` exchange returns the reserved credits exactly once; cancelling a `pending` exchange creates no ledger entry.
- Only participants can read, complete, cancel, or review an exchange.
- A reserved service cannot be updated or deleted.
- Reviews are allowed only after completion, once per author and exchange.
- `total_gagne` and `total_depense` include completed exchanges only; welcome credits and refunds are excluded.

The credit ledger is append-only. PostgreSQL constraints, row changes, and serializable transactions prevent duplicate reservations and partially applied credit transitions.

## Architecture

The assignment requires exactly one Go package and forbids `internal/`, `cmd/server/`, and `pkg/`. Clean Architecture is therefore expressed through dependency direction and file responsibilities rather than through subpackages:

```text
HTTP adapter (handlers.go, docs.go)
                 |
                 v
Application use cases (service.go)
                 |
                 v
Application and transactional persistence ports (store.go)
                 ^
                 |
PostgreSQL adapter (postgres_store.go)

Composition root (main.go) wires the adapters and use cases.
Domain data and errors live in models.go and errors.go.
```

This follows the course's entity/use-case/port/adapter separation while respecting the assignment's single-package rule. There is no repository per entity and no generic CRUD abstraction: the two domain-specific ports represent normal application access and atomic transactional access. HTTP handlers contain transport concerns only, and the PostgreSQL adapter contains SQL only.

Production uses `database/sql` and PostgreSQL. No in-memory production store or `sync.Mutex`/`sync.RWMutex` is present. The in-memory adapter exists only as a deterministic test double in `service_test.go`.

## Tests

Run the complete suite and enforce the assignment's coverage target:

```bash
go test -v -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -race ./...
go vet ./...
```

Without a local Go installation, use the Docker build stage:

```bash
docker compose run --rm go test -v -coverprofile=coverage.out ./...
docker compose run --rm go test -race ./...
docker compose run --rm go vet ./...
```

The suite contains table-driven tests, HTTP tests with `httptest`, credit lifecycle tests, error and middleware tests, and PostgreSQL concurrency coverage. Production code coverage must stay at or above 60%.

The PostgreSQL integration test creates and removes its own schema. Enable it only with a dedicated test database:

```bash
BARTERSWAP_TEST_DATABASE_URL='postgres://barterswap:barterswap@localhost:5432/barterswap?sslmode=disable' \
  go test -run TestPostgresIntegration -v
```
