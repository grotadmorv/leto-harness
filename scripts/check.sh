#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

blood check
blood lint
blood test --skip-tag runc,http

python3 pkg/curl/testdata/server.py &
server=$!
trap 'kill "$server"' EXIT
curl -s --retry 10 --retry-connrefused --retry-delay 1 -o /dev/null -d '{}' http://127.0.0.1:18080/missing
blood test --tag runc,http
