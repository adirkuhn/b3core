#!/bin/sh
# Runs once, when the database volume is new: the role that applies the
# migrations, and the database it owns.
set -eu
psql -v ON_ERROR_STOP=1 -U postgres -v pw="$MIGRATOR_PASSWORD" <<'SQL'
CREATE ROLE migrator LOGIN BYPASSRLS CREATEROLE PASSWORD :'pw';
CREATE DATABASE b3core OWNER migrator;
SQL
