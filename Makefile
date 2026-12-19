.PHONY: dev build test lint swagger migrate db db-down

# Sobe o Postgres de dev (docker compose, lendo as senhas do .env).
db:
	docker compose -f deploy/compose.yaml --env-file .env up -d

db-down:
	docker compose -f deploy/compose.yaml --env-file .env down

# API com recompilação ao salvar.
dev:
	go tool air

build:
	go build -o bin/api ./cmd/api

test:
	go test ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run

# Gera o contrato: swag v1 (Swagger 2.0) em tmp/, convertido para OpenAPI 3.0 em docs/swagger/.
# --requiredByDefault: todo campo é obrigatório, menos os com omitempty ou validate:"optional".
swagger:
	go tool swag init -d ./cmd/api,./internal -g main.go -o tmp/swagger --outputTypes json --requiredByDefault
	go run ./cmd/openapi3

migrate:
	go run ./cmd/api migrate up
