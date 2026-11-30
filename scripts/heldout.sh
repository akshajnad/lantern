#!/usr/bin/env bash
# The one held-out pass fixed in ADR-027: each method exactly once, in order.
# Refuses to start if any of these methods was already run on held-out
# (eval/heldout_runs.jsonl), so a second pass can't happen by accident; a
# deliberate rerun means editing this script and is disclosed by the README.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${OPENAI_API_KEY:?set OPENAI_API_KEY}"
export LANTERN_MAX_SPEND_USD="${LANTERN_MAX_SPEND_USD:-15}"
TSFM="${TSFM:-http://127.0.0.1:8099}"
make -s build

methods=(
  "rules|--method rules"
  "dump|--method dump"
  "lantern-ranker|--method lantern --model ranker"
  "lantern-ranker-lite|--method lantern --model ranker-lite"
  "lantern-ranker-notopo|--method lantern --model ranker --no-topology"
  "lantern-ranker-nocite|--method lantern --model ranker --no-citations"
  "lantern-ranker-historian|--method lantern --model ranker --historian"
  "lantern-ranker-timesfm|--method lantern --model ranker --forecast $TSFM"
  "lantern-ranker-historian-timesfm-scribe|--method lantern --model ranker --historian --forecast $TSFM --scribe"
  "lantern-ranker-historian-scribe|--method lantern --model ranker --historian --scribe"
)

if [[ -f eval/heldout_runs.jsonl ]]; then
  for entry in "${methods[@]}"; do
    name=${entry%%|*}
    if grep -q "\"method\":\"$name\"" eval/heldout_runs.jsonl; then
      echo "refusing: $name was already run on held-out (eval/heldout_runs.jsonl)" >&2
      exit 1
    fi
  done
fi
curl -sf "$TSFM/healthz" >/dev/null || { echo "TimesFM sidecar not reachable at $TSFM" >&2; exit 1; }

spend() {
  python3 -I -c 'import json; print("%.4f" % sum(json.loads(l)["cost_usd"] for l in open("eval/ledger.jsonl") if not json.loads(l).get("cached")))'
}
before=$(spend)
mkdir -p .cache/logs
for entry in "${methods[@]}"; do
  name=${entry%%|*}
  # shellcheck disable=SC2086
  bin/lantern eval --split heldout ${entry#*|} > ".cache/logs/heldout-$name.log" 2>&1
  printf '%-42s %s\n' "$name" "$(grep -m1 'Top-1 (' ".cache/logs/heldout-$name.log")"
done
after=$(spend)
python3 -c "print('held-out pass LLM spend: \$%.4f (ledger total \$%.2f)' % ($after - $before, $after))"
