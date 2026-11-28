#!/usr/bin/env bash
# Tear down the testbed. Pass --vm to also stop colima and free its RAM.
set -euo pipefail
kind delete cluster --name lantern || true
if [ "${1:-}" = "--vm" ]; then colima stop; fi
