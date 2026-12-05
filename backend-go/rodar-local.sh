#!/usr/bin/env sh
# Uso: ./rodar-local.sh          sobe o banco e o app
#      ./rodar-local.sh testar   roda os testes no PostgreSQL
set -eu
cd "$(dirname "$0")"

docker compose up -d --wait

if ! grep -q jackc/pgx go.mod; then
  echo "Baixando o driver do PostgreSQL..."
  go get github.com/jackc/pgx/v5@latest
  go mod tidy
fi

if [ "${1:-}" = "testar" ]; then
  TEST_DATABASE_URL="postgres://saude:saude_local@127.0.0.1:5433/saude_test?sslmode=disable" go test -count=1 ./...
else
  DATABASE_URL="postgres://saude:saude_local@127.0.0.1:5433/saude?sslmode=disable" go run .
fi
