package repository

import (
	"database/sql"
	"microblog/pkg/models"

	"github.com/google/uuid"
)

// ErrNotFound is returned by GetByName when no post matches.
var ErrNotFound = sql.ErrNoRows

type PostStore interface {
	Ping() error
	Create(*models.BlogPost) error
	GetAll() ([]*models.BlogPost, error)
	GetByID(id uuid.UUID) (*models.BlogPost, error)
	GetByName(name string) (*models.BlogPost, error)
	FetchLast10BlogPosts() ([]*models.BlogPost, error)
	Delete(id uuid.UUID) error
	Update(*models.BlogPost) error
}
