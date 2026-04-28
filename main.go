package main

import (
	"log"
	"net"
	"os"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"go-grpc-demo/db"
	pb "go-grpc-demo/proto"
	"go-grpc-demo/server"
)

func main() {
	_ = godotenv.Load()
	port := os.Getenv("PORT")
	if port == "" {
		port = "50051"
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/books?sslmode=disable"
	}

	database, err := db.New(dsn)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	defer database.Close()

	srv := server.New(database)

	grpcServer := grpc.NewServer()
	pb.RegisterBookServiceServer(grpcServer, srv)
	pb.RegisterReviewServiceServer(grpcServer, srv)
	pb.RegisterGenreServiceServer(grpcServer, srv)
	pb.RegisterResetServiceServer(grpcServer, srv)
	reflection.Register(grpcServer)

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("gRPC server listening on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
