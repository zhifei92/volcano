#!/usr/bin/env bash
#
# Report (phase 1a) / block (phase 1b) business-logic leakage into community
# scheduler files. See docs/upgrading.md section 5.2.
#
# Usage:
#   ./hack/verify-base-layer.sh            # block mode (default on 1b, exit 1 on hits)
#   BLOCK=0 ./hack/verify-base-layer.sh    # report mode (exit 0, print hits)
#   BASE=v1.16.1 ./hack/verify-base-layer.sh
#

set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "${ROOT}"

BASE=${BASE:-v1.16.1}
BLOCK=${BLOCK:-1}

if ! git rev-parse --verify "${BASE}^{commit}" >/dev/null 2>&1; then
  echo "base ref '${BASE}' not found; skip verify-base-layer" >&2
  exit 0
fi

files=$(git ls-tree -r --name-only "${BASE}" pkg/scheduler \
  | grep -E '^pkg/scheduler/(api|framework|actions|cache|metrics|conf|util)/' \
  | grep -v '_test.go$' \
  | while read -r f; do [ -f "$f" ] && echo "$f"; done || true)

if [[ -z "${files}" ]]; then
  echo "no community scheduler files to scan against ${BASE}"
  exit 0
fi

# 1a allows community files to import ea/profile while reading business attrs.
# Do not match scheduler/ea/ here until 1b removes those imports from actions/cache/framework.
# Remaining expected hits until gpumodel lands: GPUResID, eaframework, EasyAlgo, JDos.
pattern='ReclaimAble|Elasticable|JobProperty|ReqSLAMachine|OnlineTaskTimeout|PermitedOnGPU|GPUResID|eaframework|EasyAlgo|JDos'

set +e
hits=$(echo "${files}" | xargs rg -n "${pattern}" 2>/dev/null)
rc=$?
set -e

if [[ ${rc} -gt 1 ]]; then
  echo "rg failed with exit ${rc}" >&2
  exit ${rc}
fi

if [[ -n "${hits}" ]]; then
  echo "business logic still present in community files (base=${BASE}):"
  echo "${hits}"
  if [[ "${BLOCK}" == "1" ]]; then
    echo "verify-base-layer: BLOCK=1, failing" >&2
    exit 1
  fi
  echo "verify-base-layer: report mode (set BLOCK=1 to fail)"
  exit 0
fi

echo "verify-base-layer: clean against ${BASE}"
