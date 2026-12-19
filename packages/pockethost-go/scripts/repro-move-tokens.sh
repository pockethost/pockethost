#!/usr/bin/env bash
# Repro: do auth tokens survive a move (Duplicate into a newer PocketBase)?
#
# Issues tokens on an OLD PocketBase, copies the data folder the way Duplicate does (a plain file copy of the whole
# instance folder), starts the copy on a NEW engine and checks each token there.
#
#   scripts/repro-move-tokens.sh <old pocketbase binary> <new pocketbase/pocketone binary> [work dir]
#
# Tokens checked:
#   valid  a token from a normal password login, still valid when the copy starts
#   stale  a token that the old app already no longer accepts (the user's password changed after it was issued; an
#          expired token or a deleted user behaves the same way)
# For each, on both engines: GET a public collection's records with the token, and POST auth-refresh with it.
set -u
OLD=${1:?old binary}
NEW=${2:?new binary}
WORK=${3:-$(mktemp -d)}
OLD_PORT=18091
NEW_PORT=18092
mkdir -p "$WORK"
echo "work dir: $WORK"

wait_up() { # port pidfile log
  for i in $(seq 1 40); do
    if curl -s -m 2 -o /dev/null "http://127.0.0.1:$1/api/health"; then echo "ready on :$1 after ${i} tries"; return 0; fi
    if ! kill -0 "$(cat "$2")" 2>/dev/null; then echo "server exited; log:"; cat "$3"; return 1; fi
    sleep 0.5
  done
  echo "gave up on :$1 after 20 s"; tail -n 20 "$3"; return 1
}
stop() { [ -f "$1" ] && kill "$(cat "$1")" 2>/dev/null; sleep 1; rm -f "$1"; }
code() { # method url token [json]
  if [ -n "${4:-}" ]; then
    curl -s -m 5 -o /dev/null -w '%{http_code}' -X "$1" -H "Authorization: $3" -H 'Content-Type: application/json' -d "$4" "$2"
  else
    curl -s -m 5 -o /dev/null -w '%{http_code}' -X "$1" -H "Authorization: $3" "$2"
  fi
}
check() { # label port token
  local base="http://127.0.0.1:$2"
  echo "  $1: list public items=$(code GET "$base/api/collections/items/records" "$3")" \
    "auth-refresh=$(code POST "$base/api/collections/users/auth-refresh" "$3")"
}

# --- old engine -----------------------------------------------------------------------------------------------------
echo "[$(date +%T)] old: $("$OLD" --version)"
"$OLD" superuser upsert admin@example.com password123456 --dir="$WORK/old/pb_data" >"$WORK/old-upsert.log" 2>&1
nohup "$OLD" serve --dir="$WORK/old/pb_data" --http=127.0.0.1:$OLD_PORT </dev/null >"$WORK/old.log" 2>&1 &
echo $! >"$WORK/old.pid"
wait_up $OLD_PORT "$WORK/old.pid" "$WORK/old.log" || exit 1
B="http://127.0.0.1:$OLD_PORT"
SU=$(curl -s -m 5 -H 'Content-Type: application/json' -d '{"identity":"admin@example.com","password":"password123456"}' \
  "$B/api/collections/_superusers/auth-with-password" | sed -E 's/.*"token":"([^"]+)".*/\1/')
# a public collection, like an app's listing page
curl -s -m 5 -o /dev/null -H "Authorization: $SU" -H 'Content-Type: application/json' \
  -d '{"name":"items","type":"base","listRule":"","viewRule":"","fields":[{"name":"title","type":"text"}]}' \
  "$B/api/collections"
curl -s -m 5 -o /dev/null -H "Authorization: $SU" -H 'Content-Type: application/json' -d '{"title":"hello"}' \
  "$B/api/collections/items/records"
for u in valid stale; do
  curl -s -m 5 -o /dev/null -H 'Content-Type: application/json' \
    -d "{\"email\":\"$u@example.com\",\"password\":\"password123\",\"passwordConfirm\":\"password123\"}" \
    "$B/api/collections/users/records"
done
login() { curl -s -m 5 -H 'Content-Type: application/json' -d "{\"identity\":\"$1@example.com\",\"password\":\"$2\"}" \
  "$B/api/collections/users/auth-with-password" | sed -E 's/.*"token":"([^"]+)".*/\1/'; }
VALID=$(login valid password123)
STALE=$(login stale password123)
STALE_ID=$(curl -s -m 5 -H "Authorization: $SU" "$B/api/collections/users/records?filter=email='stale@example.com'" |
  sed -E 's/.*"id":"([a-z0-9]{15})".*/\1/')
# change the password: the token issued above is now dead on this app too
curl -s -m 5 -o /dev/null -X PATCH -H "Authorization: $SU" -H 'Content-Type: application/json' \
  -d '{"password":"password456","passwordConfirm":"password456"}' "$B/api/collections/users/records/$STALE_ID"
echo "old engine:"
check valid $OLD_PORT "$VALID"
check stale $OLD_PORT "$STALE"
stop "$WORK/old.pid"

# --- copy, as Duplicate does ----------------------------------------------------------------------------------------
echo "[$(date +%T)] copying the instance folder"
rm -rf "$WORK/new"
cp -Rp "$WORK/old" "$WORK/new"

# --- new engine -----------------------------------------------------------------------------------------------------
echo "[$(date +%T)] new: $("$NEW" --version)"
"$NEW" superuser upsert admin@example.com password123456 --dir="$WORK/new/pb_data" >"$WORK/new-upsert.log" 2>&1
nohup "$NEW" serve --dir="$WORK/new/pb_data" --http=127.0.0.1:$NEW_PORT </dev/null >"$WORK/new.log" 2>&1 &
echo $! >"$WORK/new.pid"
wait_up $NEW_PORT "$WORK/new.pid" "$WORK/new.log" || exit 1
echo "new engine (after the copy):"
check valid $NEW_PORT "$VALID"
check stale $NEW_PORT "$STALE"
check none $NEW_PORT ""
stop "$WORK/new.pid"
echo "[$(date +%T)] done"
