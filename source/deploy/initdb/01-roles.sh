#!/bin/sh
# Non-owner runtime role: RLS only binds roles that do not own the tables.
set -e
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" <<SQL
CREATE ROLE siak_app LOGIN PASSWORD '${SIAK_APP_PASSWORD}' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT CONNECT ON DATABASE ${POSTGRES_DB} TO siak_app;
SQL
