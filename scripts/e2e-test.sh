#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_DIR"

ROUTER_PID=""
cleanup() {
    if [ -n "$ROUTER_PID" ]; then
        kill "$ROUTER_PID" 2>/dev/null || true
        wait "$ROUTER_PID" 2>/dev/null || true
    fi
}
trap cleanup EXIT

echo "=== Building ==="
make build

echo "=== Starting router ==="
./bin/claude-router &
ROUTER_PID=$!
sleep 2

echo "=== Test 1: Health check ==="
HEALTH=$(curl -s http://127.0.0.1:8080/api/health)
echo "Health: $HEALTH"
if echo "$HEALTH" | grep -q '"status":"ok"'; then
    echo "✅ Health check passed"
else
    echo "❌ Health check failed"
    exit 1
fi

echo "=== Test 2: Status ==="
STATUS=$(curl -s http://127.0.0.1:8080/api/status)
echo "Status: $STATUS"
if echo "$STATUS" | grep -q 'current_task'; then
    echo "✅ Status check passed"
else
    echo "❌ Status check failed"
    exit 1
fi

echo "=== Test 3: Proxy request (GLM) ==="
RESPONSE=$(curl -s -w "\n%{http_code}" http://127.0.0.1:8080/v1/messages \
    -H "Content-Type: application/json" \
    -H "x-api-key: test" \
    -d '{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"Say hello in one word"}],"max_tokens":50,"stream":false}')
HTTP_CODE=$(echo "$RESPONSE" | tail -1)
BODY=$(echo "$RESPONSE" | sed '$d')
echo "HTTP: $HTTP_CODE"
echo "Body: $(echo "$BODY" | head -c 200)"

if [ "$HTTP_CODE" -ge 200 ] && [ "$HTTP_CODE" -lt 500 ]; then
    echo "✅ Proxy request completed (status $HTTP_CODE)"
else
    echo "❌ Proxy request failed (status $HTTP_CODE)"
    exit 1
fi

echo ""
echo "=== All E2E tests passed ==="
