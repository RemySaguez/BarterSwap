package main

import "context"

// TransactionStore exposes only persistence operations used inside an atomic
// unit of work. It keeps use cases independent from database/sql.
type TransactionStore interface {
	CreateUser(ctx context.Context, user *User) error
	GetUser(ctx context.Context, id int) (*User, error)
	ReplaceUserSkills(ctx context.Context, userID int, skills []Skill) error

	GetService(ctx context.Context, id int) (*Service, error)
	HasActiveExchangeForService(ctx context.Context, serviceID int) (bool, error)

	CreateExchange(ctx context.Context, exchange *Exchange) error
	GetExchange(ctx context.Context, id int) (*Exchange, error)
	SetExchangeStatus(ctx context.Context, id int, status string) error

	AddCreditTransaction(ctx context.Context, tx *CreditTransaction) error
	CreditBalance(ctx context.Context, userID int) (int, error)

	CreateReview(ctx context.Context, review *Review) error
	HasReviewByAuthor(ctx context.Context, exchangeID int, authorID int) (bool, error)
}

// ApplicationStore is the persistence port required by all BarterSwap use
// cases. It is intentionally domain-specific instead of being a generic CRUD
// repository.
type ApplicationStore interface {
	TransactionStore
	RunInTransaction(ctx context.Context, fn func(TransactionStore) error) error

	UpdateUser(ctx context.Context, user *User) error
	GetUserSkills(ctx context.Context, userID int) ([]Skill, error)

	CreateService(ctx context.Context, service *Service) error
	ListServices(ctx context.Context, filters ServiceFilters) ([]Service, error)
	UpdateService(ctx context.Context, service *Service) error
	DeleteService(ctx context.Context, id int) error
	HasUserSkill(ctx context.Context, userID int, category string) (bool, error)

	ListExchangesForUser(ctx context.Context, userID int, status string) ([]Exchange, error)

	ListReviewsForUser(ctx context.Context, userID int) ([]Review, error)
	ListReviewsForService(ctx context.Context, serviceID int) ([]Review, error)

	UserStats(ctx context.Context, userID int) (*UserStats, error)
	Ping(ctx context.Context) error
}
