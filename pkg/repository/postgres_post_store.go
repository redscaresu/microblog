package repository

import (
	"database/sql"
	"fmt"
	"log"
	"microblog/pkg/models"
	"os"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type PostgresStore struct {
	DB *sql.DB
}

func New(psqlInfo, pathToSQL string) (*PostgresStore, error) {

	query, err := os.ReadFile(pathToSQL)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("postgres", psqlInfo)
	if err != nil {
		return nil, err
	}

	err = db.Ping()
	if err != nil {
		return nil, err
	}
	log.Print("successfully connected!")

	_, err = db.Exec(string(query))
	if err != nil {
		return nil, err
	}
	log.Print("database successfully seeded!")

	return &PostgresStore{DB: db}, nil
}

func (p *PostgresStore) Ping() error {
	return p.DB.Ping()
}

func (p *PostgresStore) GetAll() ([]*models.BlogPost, error) {

	blogPosts := []*models.BlogPost{}

	rows, err := p.DB.Query("SELECT * FROM blog;")
	if err != nil {
		return nil, err
	}

	for rows.Next() {
		bp := models.NewBlogPost()
		err := rows.Scan(&bp.ID, &bp.Title, &bp.Content, &bp.Name, &bp.FormattedDate, &bp.CreatedAt, &bp.UpdatedAt)
		if err != nil {
			return nil, err
		}
		blogPosts = append(blogPosts, bp)
	}

	return blogPosts, nil
}

func (p *PostgresStore) Create(blogpost *models.BlogPost) error {
	_, err := p.DB.Exec("insert into blog values ($1,$2,$3,$4,$5,$6,$7);", blogpost.ID, blogpost.Title, blogpost.Content, blogpost.Name, blogpost.FormattedDate, blogpost.CreatedAt, blogpost.UpdatedAt)
	return err
}

func (p *PostgresStore) Delete(id uuid.UUID) error {
	_, err := p.DB.Exec("DELETE FROM blog WHERE blog_id = $1;", id)
	return err
}

func (p *PostgresStore) Update(blogpost *models.BlogPost) error {
	_, err := p.DB.Exec("UPDATE blog SET blog_title = $1, blog_post = $2, updated_at = $3 WHERE blog_id = $4;", blogpost.Title, blogpost.Content, blogpost.UpdatedAt, blogpost.ID)
	return err
}

func (p *PostgresStore) GetByID(id uuid.UUID) (*models.BlogPost, error) {

	bp := models.NewBlogPost()

	err := p.DB.QueryRow("SELECT * FROM blog WHERE blog_id = $1;", id).
		Scan(&bp.ID, &bp.Title, &bp.Content, &bp.Name, &bp.FormattedDate, &bp.CreatedAt, &bp.UpdatedAt)
	if err != nil {
		return &models.BlogPost{}, err
	}

	return bp, nil
}

func (p *PostgresStore) GetByName(name string) (*models.BlogPost, error) {

	bp := models.NewBlogPost()

	if name == "" {
		return &models.BlogPost{}, fmt.Errorf("name is empty")
	}

	err := p.DB.QueryRow("SELECT * FROM blog WHERE blog_name = $1;", name).
		Scan(&bp.ID, &bp.Title, &bp.Content, &bp.Name, &bp.FormattedDate, &bp.CreatedAt, &bp.UpdatedAt)
	if err != nil {
		return &models.BlogPost{}, err
	}

	return bp, nil
}

func (p *PostgresStore) FetchLast10BlogPosts() ([]*models.BlogPost, error) {

	blogPosts := []*models.BlogPost{}

	rows, err := p.DB.Query("SELECT * FROM blog ORDER BY created_at DESC, blog_id DESC LIMIT 10;")
	if err != nil {
		return nil, err
	}

	for rows.Next() {
		bp := models.NewBlogPost()
		err := rows.Scan(&bp.ID, &bp.Title, &bp.Content, &bp.Name, &bp.FormattedDate, &bp.CreatedAt, &bp.UpdatedAt)
		if err != nil {
			return nil, err
		}
		blogPosts = append(blogPosts, bp)
	}

	return blogPosts, nil
}

func GeneratePSQL(host, port, password, user, dbName string) (psqlInfo string) {

	if os.Getenv("LOCAL") == "local" {
		psqlInfo = fmt.Sprintf("host=%s port=%s user=%s "+
			"password=%s dbname=%s sslmode=disable",
			host, port, user, password, dbName)
	} else {
		psqlInfo = fmt.Sprintf("host=%s port=%s user=%s "+
			"password=%s dbname=%s sslmode=require options=databaseid%%3D%s",
			host, port, user, password, dbName, os.Getenv("DB_ID"))
	}

	return psqlInfo
}
