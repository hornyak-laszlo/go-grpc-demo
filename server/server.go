package server

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"go-grpc-demo/db"
	pb "go-grpc-demo/proto"
)

type Server struct {
	pb.UnimplementedBookServiceServer
	pb.UnimplementedReviewServiceServer
	pb.UnimplementedGenreServiceServer
	pb.UnimplementedResetServiceServer
	db *db.Store
}

func New(database *db.Store) *Server {
	return &Server{db: database}
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, db.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, db.ErrConflict):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, db.ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func validateID(id string) error {
	if id == "" {
		return status.Error(codes.InvalidArgument, "id is required")
	}
	return nil
}

func (s *Server) GetBooks(ctx context.Context, _ *emptypb.Empty) (*pb.GetBooksResponse, error) {
	books, err := s.db.GetBooks(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return &pb.GetBooksResponse{Books: books}, nil
}

func (s *Server) CreateBook(ctx context.Context, req *pb.CreateBookRequest) (*pb.CreateBookResponse, error) {
	if req.Title == "" {
		return nil, status.Error(codes.InvalidArgument, "title is required")
	}
	if len(req.Isbn) < 1 || len(req.Isbn) > 13 {
		return nil, status.Error(codes.InvalidArgument, "isbn must be between 1 and 13 characters")
	}
	if req.Price < 0.01 {
		return nil, status.Error(codes.InvalidArgument, "price must be at least 0.01")
	}
	if len(req.GenreIds) == 0 {
		return nil, status.Error(codes.InvalidArgument, "at least one genre is required")
	}
	resp, err := s.db.CreateBook(ctx, req)
	if err != nil {
		return nil, mapError(err)
	}
	return resp, nil
}

func (s *Server) GetBook(ctx context.Context, req *pb.GetBookRequest) (*pb.GetBookResponse, error) {
	if err := validateID(req.Id); err != nil {
		return nil, err
	}
	book, err := s.db.GetBook(ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	return &pb.GetBookResponse{Book: book}, nil
}

func (s *Server) UpdateBook(ctx context.Context, req *pb.UpdateBookRequest) (*pb.UpdateBookResponse, error) {
	if err := validateID(req.Id); err != nil {
		return nil, err
	}
	if req.Price < 0.01 {
		return nil, status.Error(codes.InvalidArgument, "price must be at least 0.01")
	}
	resp, err := s.db.UpdateBook(ctx, req.Id, req.Price, req.InStock)
	if err != nil {
		return nil, mapError(err)
	}
	return resp, nil
}

func (s *Server) DeleteBook(ctx context.Context, req *pb.DeleteBookRequest) (*emptypb.Empty, error) {
	if err := validateID(req.Id); err != nil {
		return nil, err
	}
	if err := s.db.DeleteBook(ctx, req.Id); err != nil {
		return nil, mapError(err)
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) GetReviews(ctx context.Context, _ *emptypb.Empty) (*pb.GetReviewsResponse, error) {
	reviews, err := s.db.GetReviews(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return &pb.GetReviewsResponse{Reviews: reviews}, nil
}

func (s *Server) CreateReview(ctx context.Context, req *pb.CreateReviewRequest) (*pb.CreateReviewResponse, error) {
	if req.BookId == "" {
		return nil, status.Error(codes.InvalidArgument, "bookId is required")
	}
	if req.Rating < 0 || req.Rating > 10 {
		return nil, status.Error(codes.InvalidArgument, "rating must be between 0 and 10")
	}
	if req.Text == "" {
		return nil, status.Error(codes.InvalidArgument, "text is required")
	}
	resp, err := s.db.CreateReview(ctx, req)
	if err != nil {
		return nil, mapError(err)
	}
	return resp, nil
}

func (s *Server) DeleteReview(ctx context.Context, req *pb.DeleteReviewRequest) (*emptypb.Empty, error) {
	if err := validateID(req.Id); err != nil {
		return nil, err
	}
	if err := s.db.DeleteReview(ctx, req.Id); err != nil {
		return nil, mapError(err)
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) GetGenres(ctx context.Context, _ *emptypb.Empty) (*pb.GetGenresResponse, error) {
	genres, err := s.db.GetGenres(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return &pb.GetGenresResponse{Genres: genres}, nil
}

func (s *Server) CreateGenre(ctx context.Context, req *pb.CreateGenreRequest) (*pb.CreateGenreResponse, error) {
	if req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}
	resp, err := s.db.CreateGenre(ctx, req)
	if err != nil {
		return nil, mapError(err)
	}
	return resp, nil
}

func (s *Server) GetGenre(ctx context.Context, req *pb.GetGenreRequest) (*pb.GetGenreResponse, error) {
	if err := validateID(req.Id); err != nil {
		return nil, err
	}
	genre, err := s.db.GetGenre(ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	return &pb.GetGenreResponse{Genre: genre}, nil
}

func (s *Server) DeleteGenre(ctx context.Context, req *pb.DeleteGenreRequest) (*emptypb.Empty, error) {
	if err := validateID(req.Id); err != nil {
		return nil, err
	}
	if err := s.db.DeleteGenre(ctx, req.Id); err != nil {
		return nil, mapError(err)
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) ResetDB(ctx context.Context, _ *emptypb.Empty) (*pb.ResetDBResponse, error) {
	if err := s.db.ResetDB(ctx); err != nil {
		return nil, mapError(err)
	}
	return &pb.ResetDBResponse{Status: "ok"}, nil
}
