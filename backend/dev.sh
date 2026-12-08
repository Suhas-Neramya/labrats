#!/bin/sh
# Build and run. After a compile error, stay alive so the next sync can restart.
if go build -o /tmp/server ./cmd/server; then
  exec /tmp/server
fi
echo "Build failed. Fix the error and save; the service restarts automatically." >&2
exec sleep infinity
