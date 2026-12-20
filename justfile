# Show the list of recipes
default:
    @just --list

# Generate code (sqlc + templ); run by hand after editing SQL or templates
generate:
    go generate ./...

# Build the binary into tmp/
build:
    go build -o tmp/magpie ./cmd/magpie

# Run all tests
test:
    go test ./...

# Run linting checks
lint:
    golangci-lint run

# Format all code
fmt:
    treefmt

# Run the server locally with a dev user (pass extra flags after)
run *args:
    mkdir -p dev
    go run ./cmd/magpie --log-format pretty serve --dev-user dev --db dev/magpie.db {{ args }}

# Run the server, restarting on Go and static file changes
dev:
    reflex -r '\.(go|css|js)$' -s -- just run
