#!/bin/sh
set -eu

DURATION="${DURATION:-30}"
THREADS="${THREADS:-$(nproc)}"
RESULT_FILE="${RESULT_FILE:-/dev/termination-log}"

output="$(sysbench cpu --threads="$THREADS" --time="$DURATION" run)"
score="$(printf '%s\n' "$output" | awk '/events per second:/ {print int($4)}')"

if [ -z "$score" ]; then
  echo "could not parse sysbench output" >&2
  printf '%s\n' "$output" >&2
  exit 1
fi

echo "score=$score threads=$THREADS duration=${DURATION}s"
printf '{"score":%s,"threads":%s,"durationSeconds":%s}\n' "$score" "$THREADS" "$DURATION" > "$RESULT_FILE"