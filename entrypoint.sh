#!/bin/bash
set -e

export HTTP_PORT=":${PORT:-8080}"

# for instant shutdown when hit SIGINT/SIGTERM
trap 'kill $(jobs -p) 2>/dev/null' SIGTERM SIGINT

/app/simulastro_server &
GO_PID=$!

sleep 1

/app/engine_bin &
ENGINE_PID=$!

wait -n
exit $?