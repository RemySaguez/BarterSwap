package main

import "context"

// Store définit le contrat de persistance utilisé par la couche métier.
type Store interface {
	RunTx(ctx context.Context, fn func(Store) error) error

	CreateUser(ctx context.Context, user *User) error
	GetUser(ctx context.Context, id int) (*User, error)
	UpdateUser(ctx context.Context, user *User) error
	ReplaceUserSkills(ctx context.Context, userID int, skills []Skill) error
	GetUserSkills(ctx context.Context, userID int) ([]Skill, error)

	CreateService(ctx context.Context, service *ServiceOffer) error
	GetService(ctx context.Context, id int) (*ServiceOffer, error)
	ListServices(ctx context.Context, filters ServiceFilters) ([]ServiceOffer, error)
	UpdateService(ctx context.Context, service *ServiceOffer) error
	DeleteService(ctx context.Context, id int) error
	HasUserSkill(ctx context.Context, userID int, category string) (bool, error)

	CreateExchange(ctx context.Context, exchange *Exchange) error
	GetExchange(ctx context.Context, id int) (*Exchange, error)
	ListExchangesForUser(ctx context.Context, userID int, status string) ([]Exchange, error)
	HasActiveExchangeForService(ctx context.Context, serviceID int) (bool, error)
	SetExchangeStatus(ctx context.Context, id int, status string) error

	AddCreditTransaction(ctx context.Context, tx *CreditTransaction) error
	CreditBalance(ctx context.Context, userID int) (int, error)

	CreateReview(ctx context.Context, review *Review) error
	ListReviewsForUser(ctx context.Context, userID int) ([]Review, error)
	ListReviewsForService(ctx context.Context, serviceID int) ([]Review, error)
	HasReviewByAuthor(ctx context.Context, exchangeID int, authorID int) (bool, error)

	UserStats(ctx context.Context, userID int) (*UserStats, error)

	Ping(ctx context.Context) error
}
