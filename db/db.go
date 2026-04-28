package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	pb "go-grpc-demo/proto"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("conflict")
	ErrInvalidArgument = errors.New("invalid argument")
)

type Store struct {
	pool *pgxpool.Pool
}

func New(dsn string) (*Store, error) {
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func formatPrice(price float64) string {
	return fmt.Sprintf("%.2f", price)
}

func formatTime(t time.Time) string {
	return t.Format(time.RFC3339)
}

func parseDateTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err == nil {
		return t, nil
	}
	t, err = time.Parse("2006-01-02", s)
	if err == nil {
		return t, nil
	}
	return time.Time{}, err
}

func isConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func isNotFound(err error) bool {
	return err == pgx.ErrNoRows
}

// GetBooks returns all books with their genres.
func (s *Store) GetBooks(ctx context.Context) ([]*pb.Book, error) {
	query := `
		SELECT b."id", b."createdAt", b."updatedAt", b."title", b."isbn", b."publishedAt", b."price", b."inStock",
		       g."id", g."createdAt", g."name"
		FROM "Book" b
		LEFT JOIN "GenresOnBooks" gb ON b."id" = gb."bookId"
		LEFT JOIN "Genre" g ON gb."genreId" = g."id"
		ORDER BY b."createdAt"
	`
	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookIDs := []string{}
	booksMap := make(map[string]*pb.Book)
	for rows.Next() {
		var bID, bTitle, bIsbn string
		var bCreatedAt, bUpdatedAt, bPublishedAt time.Time
		var bPrice float64
		var bInStock bool
		var gID *string
		var gCreatedAt *time.Time
		var gName *string

		err := rows.Scan(&bID, &bCreatedAt, &bUpdatedAt, &bTitle, &bIsbn, &bPublishedAt, &bPrice, &bInStock,
			&gID, &gCreatedAt, &gName)
		if err != nil {
			return nil, err
		}

		book, ok := booksMap[bID]
		if !ok {
			book = &pb.Book{
				Id:          bID,
				CreatedAt:   formatTime(bCreatedAt),
				UpdatedAt:   formatTime(bUpdatedAt),
				Title:       bTitle,
				Isbn:        bIsbn,
				PublishedAt: formatTime(bPublishedAt),
				Price:       formatPrice(bPrice),
				InStock:     bInStock,
			}
			booksMap[bID] = book
			bookIDs = append(bookIDs, bID)
		}

		if gID != nil && *gID != "" {
			book.Genres = append(book.Genres, &pb.BookGenre{
				BookId:  bID,
				GenreId: *gID,
				Genre: &pb.Genre{
					Id:        *gID,
					CreatedAt: formatTime(*gCreatedAt),
					Name:      *gName,
				},
			})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	books := make([]*pb.Book, 0, len(booksMap))
	for _, id := range bookIDs {
		books = append(books, booksMap[id])
	}
	return books, nil
}

// CreateBook creates a new book and links genres.
func (s *Store) CreateBook(ctx context.Context, req *pb.CreateBookRequest) (*pb.CreateBookResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	publishedAt, err := parseDateTime(req.PublishedAt)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid publishedAt: %v", ErrInvalidArgument, err)
	}

	var bookID string
	var createdAt, updatedAt time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO "Book" ("title", "isbn", "publishedAt", "price", "inStock")
		VALUES ($1, $2, $3, $4, $5)
		RETURNING "id", "createdAt", "updatedAt"
	`, req.Title, req.Isbn, publishedAt, req.Price, req.InStock).Scan(&bookID, &createdAt, &updatedAt)
	if err != nil {
		if isConflict(err) {
			return nil, fmt.Errorf("%w: %v", ErrConflict, err)
		}
		return nil, err
	}

	for _, genreID := range req.GenreIds {
		_, err = tx.Exec(ctx, `
			INSERT INTO "GenresOnBooks" ("bookId", "genreId")
			VALUES ($1, $2)
		`, bookID, genreID)
		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &pb.CreateBookResponse{
		Id:          bookID,
		CreatedAt:   formatTime(createdAt),
		UpdatedAt:   formatTime(updatedAt),
		Title:       req.Title,
		Isbn:        req.Isbn,
		PublishedAt: formatTime(publishedAt),
		Price:       formatPrice(req.Price),
		InStock:     req.InStock,
	}, nil
}

// GetBook returns a single book with genres and reviews.
func (s *Store) GetBook(ctx context.Context, id string) (*pb.Book, error) {
	var book pb.Book
	var createdAt, updatedAt, publishedAt time.Time
	var price float64
	err := s.pool.QueryRow(ctx, `
		SELECT "id", "createdAt", "updatedAt", "title", "isbn", "publishedAt", "price", "inStock"
		FROM "Book" WHERE "id" = $1
	`, id).Scan(&book.Id, &createdAt, &updatedAt, &book.Title, &book.Isbn, &publishedAt, &price, &book.InStock)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	book.CreatedAt = formatTime(createdAt)
	book.UpdatedAt = formatTime(updatedAt)
	book.PublishedAt = formatTime(publishedAt)
	book.Price = formatPrice(price)

	gRows, err := s.pool.Query(ctx, `
		SELECT g."id", g."createdAt", g."name"
		FROM "Genre" g
		INNER JOIN "GenresOnBooks" gb ON g."id" = gb."genreId"
		WHERE gb."bookId" = $1
	`, id)
	if err != nil {
		return nil, err
	}
	defer gRows.Close()
	for gRows.Next() {
		var gID, gName string
		var gCreatedAt time.Time
		if err := gRows.Scan(&gID, &gCreatedAt, &gName); err != nil {
			return nil, err
		}
		book.Genres = append(book.Genres, &pb.BookGenre{
			BookId:  id,
			GenreId: gID,
			Genre: &pb.Genre{
				Id:        gID,
				CreatedAt: formatTime(gCreatedAt),
				Name:      gName,
			},
		})
	}
	if err := gRows.Err(); err != nil {
		return nil, err
	}

	rRows, err := s.pool.Query(ctx, `
		SELECT "id", "createdAt", "updatedAt", "bookId", "rating", "text"
		FROM "Review" WHERE "bookId" = $1
	`, id)
	if err != nil {
		return nil, err
	}
	defer rRows.Close()
	for rRows.Next() {
		var r pb.Review
		var rCreatedAt, rUpdatedAt time.Time
		if err := rRows.Scan(&r.Id, &rCreatedAt, &rUpdatedAt, &r.BookId, &r.Rating, &r.Text); err != nil {
			return nil, err
		}
		r.CreatedAt = formatTime(rCreatedAt)
		r.UpdatedAt = formatTime(rUpdatedAt)
		book.Reviews = append(book.Reviews, &r)
	}
	if err := rRows.Err(); err != nil {
		return nil, err
	}

	return &book, nil
}

// UpdateBook updates price and inStock for a book.
func (s *Store) UpdateBook(ctx context.Context, id string, price float64, inStock bool) (*pb.UpdateBookResponse, error) {
	var resp pb.UpdateBookResponse
	var createdAt, updatedAt, publishedAt time.Time
	err := s.pool.QueryRow(ctx, `
		UPDATE "Book" SET "price" = $1, "inStock" = $2, "updatedAt" = now()
		WHERE "id" = $3
		RETURNING "id", "createdAt", "updatedAt", "title", "isbn", "publishedAt", "price", "inStock"
	`, price, inStock, id).Scan(&resp.Id, &createdAt, &updatedAt, &resp.Title, &resp.Isbn, &publishedAt, &price, &resp.InStock)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	resp.CreatedAt = formatTime(createdAt)
	resp.UpdatedAt = formatTime(updatedAt)
	resp.PublishedAt = formatTime(publishedAt)
	resp.Price = formatPrice(price)
	return &resp, nil
}

// DeleteBook deletes a book by id.
func (s *Store) DeleteBook(ctx context.Context, id string) error {
	res, err := s.pool.Exec(ctx, `DELETE FROM "Book" WHERE "id" = $1`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetReviews returns all reviews.
func (s *Store) GetReviews(ctx context.Context) ([]*pb.Review, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT "id", "createdAt", "updatedAt", "bookId", "rating", "text"
		FROM "Review" ORDER BY "createdAt"
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reviews []*pb.Review
	for rows.Next() {
		var r pb.Review
		var rCreatedAt, rUpdatedAt time.Time
		if err := rows.Scan(&r.Id, &rCreatedAt, &rUpdatedAt, &r.BookId, &r.Rating, &r.Text); err != nil {
			return nil, err
		}
		r.CreatedAt = formatTime(rCreatedAt)
		r.UpdatedAt = formatTime(rUpdatedAt)
		reviews = append(reviews, &r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return reviews, nil
}

// CreateReview creates a review for a book.
func (s *Store) CreateReview(ctx context.Context, req *pb.CreateReviewRequest) (*pb.CreateReviewResponse, error) {
	var id string
	var createdAt, updatedAt time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO "Review" ("bookId", "rating", "text")
		VALUES ($1, $2, $3)
		RETURNING "id", "createdAt", "updatedAt"
	`, req.BookId, req.Rating, req.Text).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		if isFKViolation(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &pb.CreateReviewResponse{
		Id:        id,
		CreatedAt: formatTime(createdAt),
		UpdatedAt: formatTime(updatedAt),
		BookId:    req.BookId,
		Rating:    req.Rating,
		Text:      req.Text,
	}, nil
}

// DeleteReview deletes a review by id.
func (s *Store) DeleteReview(ctx context.Context, id string) error {
	res, err := s.pool.Exec(ctx, `DELETE FROM "Review" WHERE "id" = $1`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetGenres returns all genres.
func (s *Store) GetGenres(ctx context.Context) ([]*pb.Genre, error) {
	rows, err := s.pool.Query(ctx, `SELECT "id", "createdAt", "name" FROM "Genre" ORDER BY "createdAt"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var genres []*pb.Genre
	for rows.Next() {
		var g pb.Genre
		var createdAt time.Time
		if err := rows.Scan(&g.Id, &createdAt, &g.Name); err != nil {
			return nil, err
		}
		g.CreatedAt = formatTime(createdAt)
		genres = append(genres, &g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return genres, nil
}

// CreateGenre creates a new genre.
func (s *Store) CreateGenre(ctx context.Context, req *pb.CreateGenreRequest) (*pb.CreateGenreResponse, error) {
	var id string
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO "Genre" ("name") VALUES ($1)
		RETURNING "id", "createdAt"
	`, req.Name).Scan(&id, &createdAt)
	if err != nil {
		if isConflict(err) {
			return nil, fmt.Errorf("%w: %v", ErrConflict, err)
		}
		return nil, err
	}
	return &pb.CreateGenreResponse{
		Id:        id,
		CreatedAt: formatTime(createdAt),
		Name:      req.Name,
	}, nil
}

// GetGenre returns a genre by id.
func (s *Store) GetGenre(ctx context.Context, id string) (*pb.Genre, error) {
	var g pb.Genre
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `SELECT "id", "createdAt", "name" FROM "Genre" WHERE "id" = $1`, id).Scan(&g.Id, &createdAt, &g.Name)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	g.CreatedAt = formatTime(createdAt)
	return &g, nil
}

// DeleteGenre deletes a genre by id.
func (s *Store) DeleteGenre(ctx context.Context, id string) error {
	res, err := s.pool.Exec(ctx, `DELETE FROM "Genre" WHERE "id" = $1`, id)
	if err != nil {
		if isFKViolation(err) {
			return fmt.Errorf("%w: %v", ErrConflict, err)
		}
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ResetDB truncates and re-seeds the database using seed.sql.
func (s *Store) ResetDB(ctx context.Context) error {
	data, err := os.ReadFile("seed.sql")
	if err != nil {
		return fmt.Errorf("failed to read seed.sql: %w", err)
	}
	_, err = s.pool.Exec(ctx, string(data))
	return err
}
