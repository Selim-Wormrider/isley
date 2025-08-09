#!/usr/bin/env bash
set -euo pipefail

echo "Waiting for Postgres..."
until pg_isready -h "$ISLEY_DB_HOST" -p "$ISLEY_DB_PORT" -U "$ISLEY_DB_USER" >/dev/null 2>&1; do
  sleep 1
done
echo "Postgres is ready."

echo "Running recipes migration..."
psql "postgresql://${ISLEY_DB_USER}:${ISLEY_DB_PASSWORD}@${ISLEY_DB_HOST}:${ISLEY_DB_PORT}/${ISLEY_DB_NAME}" \
  -v ON_ERROR_STOP=1 -f /migrations/001_recipes.sql

echo "Migration complete."

