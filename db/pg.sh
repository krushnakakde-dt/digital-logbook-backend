#!/bin/bash
# The app's own PostgreSQL server. It is separate from any other server on this Mac.
# It uses the PostgreSQL 16 programs you already have installed, but runs as your user.
#
#   bash db/pg.sh init     create the server (once): role logsheet, databases logsheet + logsheet_test
#   bash db/pg.sh start    start it   (also: make db-up)
#   bash db/pg.sh stop     stop it    (also: make db-down)
#   bash db/pg.sh status   is it running?
#   bash db/pg.sh psql     open a SQL prompt on the app database
#
# pgAdmin: register a server with host localhost, port 5434, user logsheet, password logsheet.
set -euo pipefail

PGBIN=${PGBIN:-/Library/PostgreSQL/16/bin}
BASE="$HOME/Library/Application Support/Logsheet"
DATA="$BASE/pgdata"
LOG="$BASE/postgres.log"
PORT=5434
USER_NAME=logsheet
PASSWORD=logsheet

case "${1:-}" in
  init)
    if [ -f "$DATA/PG_VERSION" ]; then echo "Already created at $DATA"; exit 0; fi
    mkdir -p "$BASE"
    PWF=$(mktemp); printf '%s' "$PASSWORD" > "$PWF"
    "$PGBIN/initdb" -D "$DATA" -U "$USER_NAME" --pwfile="$PWF" \
      --auth-local=scram-sha-256 --auth-host=scram-sha-256 -E UTF8 --locale=en_US.UTF-8 >/dev/null
    rm -f "$PWF"
    cat >> "$DATA/postgresql.conf" <<CONF

# Logsheet app server
listen_addresses = 'localhost'
port = $PORT
timezone = 'Asia/Kolkata'
log_timezone = 'Asia/Kolkata'
unix_socket_directories = '/tmp'
CONF
    "$PGBIN/pg_ctl" -D "$DATA" -l "$LOG" -w start
    PGPASSWORD=$PASSWORD "$PGBIN/psql" -h localhost -p $PORT -U $USER_NAME -d postgres -v ON_ERROR_STOP=1 -q \
      -c "CREATE DATABASE logsheet" -c "CREATE DATABASE logsheet_test"
    echo "Created. Server running on localhost:$PORT"
    ;;
  start)
    if "$PGBIN/pg_ctl" -D "$DATA" status >/dev/null 2>&1; then echo "Already running on localhost:$PORT"; exit 0; fi
    "$PGBIN/pg_ctl" -D "$DATA" -l "$LOG" -w start
    ;;
  stop)   "$PGBIN/pg_ctl" -D "$DATA" -w stop ;;
  status) "$PGBIN/pg_ctl" -D "$DATA" status ;;
  psql)   PGPASSWORD=$PASSWORD exec "$PGBIN/psql" -h localhost -p $PORT -U $USER_NAME -d logsheet ;;
  *) echo "usage: bash db/pg.sh init|start|stop|status|psql"; exit 1 ;;
esac
