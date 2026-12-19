#!/usr/bin/env bash
# Repro: a PocketPages 0.x app (npm `pocketpages` in pb_hooks) after Duplicate into a Pocker region.
#
# Builds a small 0.x app from npm (pocketpages 0.22.6 with the ejs, js-sdk and auth plugins), then starts it as a
# Pocker instance with the edge's egress policy on, using the TestPocketPages0xOnPocker harness in a PocketOne checkout
# (ext/standard/pocketpages0x_repro_test.go, branch claude/pocketpages-0x-on-pocker).
#
#   packages/pockethost-go/scripts/repro-pocketpages-0x-on-pocker.sh /path/to/pocketone [workdir]
#
# On PocketOne without that branch's fixes, GET /sdk answers 500 ("not a constructor": require() picks the SDK's ES
# build) and, past that, the SDK's call to http://localhost:8090 is refused. With them, every request answers 200.
set -euo pipefail

P1=${1:?usage: $0 /path/to/pocketone [workdir]}
WORK=${2:-$(mktemp -d)}
APP="$WORK/app"
echo "$(date +%T) app folder: $APP"
rm -rf "$APP"
mkdir -p "$APP/pb_hooks/pages"

cat >"$APP/package.json" <<'EOF'
{
  "private": true,
  "dependencies": {
    "pocketpages": "0.22.6",
    "pocketpages-plugin-ejs": "0.2.1",
    "pocketpages-plugin-js-sdk": "0.3.1",
    "pocketpages-plugin-auth": "0.3.1"
  }
}
EOF
echo "require('pocketpages')" >"$APP/pb_hooks/pocketpages.pb.js"
cat >"$APP/pb_hooks/pages/+config.js" <<'EOF'
module.exports = {
  plugins: ['pocketpages-plugin-ejs', 'pocketpages-plugin-js-sdk', 'pocketpages-plugin-auth'],
}
EOF
cat >"$APP/pb_hooks/pages/index.ejs" <<'EOF'
<p>sum=<%= 1 + 2 %></p>
EOF
# the auth starter's login page does this on every GET
cat >"$APP/pb_hooks/pages/sdk.ejs" <<'EOF'
<% const methods = pb().collection('users').listAuthMethods() %>
<p>password auth: <%= methods.password.enabled %></p>
EOF

echo "$(date +%T) npm install (log: $WORK/npm.log)"
(cd "$APP" && npm install --no-audit --no-fund >"$WORK/npm.log" 2>&1)
echo "$(date +%T) npm install done"

echo "$(date +%T) go test (log: $WORK/test.log)"
set +e
(cd "$P1/ext/standard" && POCKETPAGES_APP="$APP" POCKETPAGES_REQS=$'GET /\nGET /sdk' \
  GOTOOLCHAIN=local go test -run TestPocketPages0xOnPocker -v -count=1 . >"$WORK/test.log" 2>&1)
code=$?
set -e
echo "$(date +%T) go test exit=$code"
grep -E 'pocketpages0x_repro_test.go:[0-9]+: (GET|POST)' "$WORK/test.log" || true
grep -o '"message":"ERROR[^"]\{0,200\}' "$WORK/test.log" || true
