#!/usr/bin/env bash
set -euo pipefail

STATE_FILE="${RUNNER_TEMP:?}/previous-release"
workload=deployment/clipsync-relay

revision() {
  kubectl -n "${NAMESPACE:?}" get "$workload" "$@" \
    -o jsonpath='{.metadata.annotations.deployment\.kubernetes\.io/revision}'
}

smoke() {
  local failed=0 expected url code attempt
  while [ "$#" -ge 2 ]; do
    expected="$1"
    url="$2"
    shift 2
    for attempt in 1 2 3 4 5 6; do
      code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 15 "${url}" || true)"
      [ "${code}" = "${expected}" ] && break
      [ "${attempt}" -lt 6 ] && sleep 10
    done
    if [ "${code}" = "${expected}" ]; then
      echo "OK   ${code} ${url}"
    else
      echo "FAIL ${code} ${url} (expected ${expected})" >&2
      failed=1
    fi
  done
  return "${failed}"
}

# Roll workloads back to the recorded release, skipping those that were new or unchanged.
case "${1:-}" in
  record)
    revision --ignore-not-found > "$STATE_FILE"
    ;;
  smoke)
    shift
    (( $# > 0 && $# % 2 == 0 )) || exit 2
    smoke "$@"
    ;;
  restore)
    [[ -s "$STATE_FILE" ]] || exit 0
    previous=$(<"$STATE_FILE")
    current=$(revision)
    [[ "$current" != "$previous" ]] || exit 0
    kubectl -n "$NAMESPACE" rollout undo "$workload" --to-revision="$previous"
    kubectl -n "$NAMESPACE" rollout status "$workload" --timeout=300s
    ;;
  *)
    echo "Usage: $0 record | smoke CODE URL [CODE URL]... | restore" >&2
    exit 2
    ;;
esac
