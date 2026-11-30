#!/usr/bin/env bash
# The Phase 4 dev battery (docs/PLAN.md). Runs every method and ablation on
# the dev split twice: the second pass must make no new paid LLM calls (the
# prompts are deterministic and cached), which is printed as a check.
# Needs OPENAI_API_KEY and, for the TimesFM rows, the sidecar:
#   uv run --project tools/tsfm python -I tools/tsfm/server.py
set -euo pipefail
cd "$(dirname "$0")/.."
: "${OPENAI_API_KEY:?set OPENAI_API_KEY}"
export LANTERN_MAX_SPEND_USD="${LANTERN_MAX_SPEND_USD:-15}"
TSFM="${TSFM:-http://127.0.0.1:8099}"
make -s build

spend() {
  python3 -c 'import json; print("%.4f" % sum(json.loads(l)["cost_usd"] for l in open("eval/ledger.jsonl") if not json.loads(l).get("cached")))' 2>/dev/null || echo 0
}

methods=(
  "--method rules"
  "--method lantern --model ranker"
  "--method lantern --model ranker-lite"
  "--method dump"
  "--method lantern --model ranker --no-topology"
  "--method lantern --model ranker --no-citations"
  "--method lantern --model ranker --historian"
  "--method lantern --model ranker --forecast $TSFM"
  "--method lantern --model ranker --historian --forecast $TSFM --scribe"
)

mkdir -p .cache/logs
for pass in 1 2; do
  before=$(spend)
  for m in "${methods[@]}"; do
    # shellcheck disable=SC2086
    bin/lantern eval --split dev $m > .cache/logs/phase4-eval.log 2>&1
    printf '%-75s %s\n' "$m" "$(grep -m1 'Top-1 (' .cache/logs/phase4-eval.log)"
  done
  after=$(spend)
  python3 -c "print('pass $pass new LLM spend: \$%.4f (ledger total \$%.2f)' % ($after - $before, $after))"
done
