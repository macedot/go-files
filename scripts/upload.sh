#!/usr/bin/env bash
set -euo pipefail

# Chunked upload helper for go-share.
# Usage: ./upload.sh <file>
# Environment:
#   BASE_URL  defaults to http://localhost:8080

BASE_URL="${BASE_URL:-http://localhost:8080}"
CHUNK_SIZE="${CHUNK_SIZE:-10485760}" # 10 MiB, must match backend default

if [ $# -ne 1 ]; then
  echo "Usage: $0 <file>" >&2
  exit 1
fi

FILE="$1"
if [ ! -f "$FILE" ]; then
  echo "File not found: $FILE" >&2
  exit 1
fi

SIZE=$(stat -f%z "$FILE" 2>/dev/null || stat -c%s "$FILE" 2>/dev/null)
FILENAME=$(basename "$FILE")
MIME=$(file -b --mime-type "$FILE" 2>/dev/null || echo "application/octet-stream")

echo "Initializing upload of $FILENAME ($SIZE bytes)..."

INIT_RESPONSE=$(curl -s -X POST "$BASE_URL/api/upload/init" \
  -H "Content-Type: application/json" \
  -d "{\"filename\":\"$FILENAME\",\"size\":$SIZE,\"mime_type\":\"$MIME\"}")

SESSION_ID=$(echo "$INIT_RESPONSE" | grep -o '"session_id":"[^"]*' | cut -d'"' -f4)
CHUNK_SIZE=$(echo "$INIT_RESPONSE" | grep -o '"chunk_size":[0-9]*' | cut -d':' -f2)
TOTAL_CHUNKS=$(echo "$INIT_RESPONSE" | grep -o '"total_chunks":[0-9]*' | cut -d':' -f2)

if [ -z "$SESSION_ID" ]; then
  echo "Failed to initialize upload: $INIT_RESPONSE" >&2
  exit 1
fi

echo "Session: $SESSION_ID, chunks: $TOTAL_CHUNKS, chunk size: $CHUNK_SIZE"

for i in $(seq 0 $((TOTAL_CHUNKS - 1))); do
  START=$((i * CHUNK_SIZE))
  END=$((START + CHUNK_SIZE))
  if [ "$END" -gt "$SIZE" ]; then
    END=$SIZE
  fi
  CHUNK_LEN=$((END - START))

  printf "Uploading chunk %d/%d (%d bytes)...\n" "$((i + 1))" "$TOTAL_CHUNKS" "$CHUNK_LEN"

  dd if="$FILE" bs=1 skip="$START" count="$CHUNK_LEN" 2>/dev/null | \
    curl -s -X POST "$BASE_URL/api/upload/chunk" \
      -F "session_id=$SESSION_ID" \
      -F "index=$i" \
      -F "data=@-;filename=chunk-$i" >/dev/null

done

echo "Finalizing upload..."
FINAL_RESPONSE=$(curl -s -X POST "$BASE_URL/api/upload/finalize" \
  -H "Content-Type: application/json" \
  -d "{\"session_id\":\"$SESSION_ID\"}")

echo "$FINAL_RESPONSE" | grep -o '"landing_url":"[^"]*' | cut -d'"' -f4
