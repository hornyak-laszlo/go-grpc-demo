# go-grpc-demo

A gRPC server that exposes the services defined in the OpenAPI Books API spec, backed by a PostgreSQL database matching the Prisma schema.

## Services

| Service         | Methods                                                         |
|-----------------|-----------------------------------------------------------------|
| `BookService`   | `GetBooks`, `CreateBook`, `GetBook`, `UpdateBook`, `DeleteBook` |
| `ReviewService` | `GetReviews`, `CreateReview`, `DeleteReview`                    |
| `GenreService`  | `GetGenres`, `CreateGenre`, `GetGenre`, `DeleteGenre`           |
| `ResetService`  | `ResetDB`                                                       |

## Prerequisites

- Go 1.21+
- PostgreSQL running locally
- `protoc` (only needed to regenerate protobuf code)

## Setup

Copy the example env file and adjust to your database:

```bash
cp .env.example .env
```

Make sure the database exists and the schema from `schema.prisma` has been applied.

## Run

```bash
go run main.go
```

The server listens on the port from `PORT` (default `50051`).

## Regenerate protobuf code

If you modify `proto/books.proto`:

```bash
protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
       proto/books.proto
```

## Reset database

Call the `ResetDB` RPC or run the statements in `seed.sql` manually.
