#!/usr/bin/env bash
set -euo pipefail
umask 077

APP_ID="${APPLE_APP_ID:-6850811338}"
VERSION="${VERSION:?VERSION is required}"
BUILD_NUMBER="${BUILD_NUMBER:?BUILD_NUMBER is required}"

for var in APPLE_ASC_KEY_ID APPLE_ASC_ISSUER_ID APPLE_ASC_KEY_P8; do
  if [ -z "${!var:-}" ]; then
    echo "::error::$var secret is required to submit to the App Store" >&2
    exit 1
  fi
done

API_BASE="https://api.appstoreconnect.apple.com/v1"

work="$(mktemp -d)"
cleanup() {
  rm -rf "$work"
}
trap cleanup EXIT

KEY_FILE="$work/AuthKey.p8"
printf '%s' "$APPLE_ASC_KEY_P8" | base64 --decode > "$KEY_FILE"
chmod 600 "$KEY_FILE"

TOKEN=""
TOKEN_ISSUED=0

refresh_token() {
  local now
  now="$(date +%s)"
  if [ -n "$TOKEN" ] && [ $((now - TOKEN_ISSUED)) -lt 600 ]; then
    return 0
  fi
  TOKEN="$(python3 - "$APPLE_ASC_KEY_ID" "$APPLE_ASC_ISSUER_ID" "$KEY_FILE" "$now" <<'PY'
import base64, json, subprocess, sys

key_id, issuer_id, key_file, now_s = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])

def b64u(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()

header = b64u(json.dumps({"alg": "ES256", "kid": key_id, "typ": "JWT"}, separators=(",", ":")).encode())
payload = b64u(json.dumps({
    "iss": issuer_id,
    "iat": now_s,
    "exp": now_s + 900,
    "aud": "appstoreconnect-v1",
}, separators=(",", ":")).encode())
signing_input = f"{header}.{payload}".encode()

der = subprocess.check_output(["openssl", "dgst", "-sha256", "-sign", key_file], input=signing_input)

# Parse ASN.1 SEQUENCE { INTEGER r, INTEGER s } into raw 64-byte r||s for ES256 JWS.
if der[0] != 0x30:
    raise ValueError("unexpected ASN.1 signature header")
idx = 2 if der[1] < 0x80 else 2 + (der[1] & 0x7F)
parts = []
for _ in range(2):
    if der[idx] != 0x02:
        raise ValueError("expected ASN.1 INTEGER")
    length = der[idx + 1]
    val = der[idx + 2 : idx + 2 + length]
    idx += 2 + length
    parts.append(int.from_bytes(val, "big").to_bytes(32, "big"))

print(f"{header}.{payload}.{b64u(parts[0] + parts[1])}")
PY
)"
  TOKEN_ISSUED="$now"
}

api() {
  local method="$1" path="$2"
  shift 2
  refresh_token
  local body="$work/response.json" code
  code="$(curl -sS -o "$body" -w '%{http_code}' -X "$method" \
    -H "Authorization: Bearer ${TOKEN}" \
    -H "Content-Type: application/json" \
    "${API_BASE}${path}" "$@")"
  if [ "$code" -lt 200 ] || [ "$code" -ge 300 ]; then
    echo "::error::${method} ${path} returned HTTP ${code}" >&2
    cat "$body" >&2
    echo >&2
    return 1
  fi
  cat "$body"
}

echo "Waiting for App Store Connect build ${VERSION} (${BUILD_NUMBER}) to finish processing..."
BUILD_ID=""
for attempt in $(seq 1 90); do
  builds_json="$(api GET "/builds?filter%5Bapp%5D=${APP_ID}&filter%5BpreReleaseVersion.version%5D=${VERSION}&filter%5Bversion%5D=${BUILD_NUMBER}&limit=1")"
  state="$(jq -r '.data[0].attributes.processingState // "NOT_FOUND"' <<< "$builds_json")"
  echo "Build ${VERSION} (${BUILD_NUMBER}) state: ${state} (${attempt}/90)"
  case "$state" in
    VALID)
      BUILD_ID="$(jq -er '.data[0].id' <<< "$builds_json")"
      break
      ;;
    NOT_FOUND|PROCESSING)
      sleep 20
      ;;
    *)
      jq '.data[0]' <<< "$builds_json" >&2
      echo "::error::Build ${VERSION} (${BUILD_NUMBER}) ended in state ${state}" >&2
      exit 1
      ;;
  esac
done

if [ -z "$BUILD_ID" ]; then
  echo "::error::Timed out waiting for build ${VERSION} (${BUILD_NUMBER}) to become VALID" >&2
  exit 1
fi

echo "Checking App Store versions for app ${APP_ID}..."
versions_json="$(api GET "/apps/${APP_ID}/appStoreVersions?filter%5Bplatform%5D=IOS&limit=20")"
VERSION_ID="$(jq -r --arg v "$VERSION" '.data[] | select(.attributes.versionString == $v) | .id' <<< "$versions_json" | head -n 1)"
VERSION_STATE="$(jq -r --arg v "$VERSION" '.data[] | select(.attributes.versionString == $v) | .attributes.appStoreState' <<< "$versions_json" | head -n 1)"

if [ -n "$VERSION_ID" ]; then
  case "$VERSION_STATE" in
    WAITING_FOR_REVIEW|IN_REVIEW|PENDING_DEVELOPER_RELEASE|READY_FOR_SALE)
      echo "Version ${VERSION} is already in state ${VERSION_STATE}; nothing to submit."
      exit 0
      ;;
  esac
else
  # Apple allows only one editable iOS version at a time; reuse it if one exists.
  editable_id="$(jq -r '.data[] | select(.attributes.appStoreState == "PREPARE_FOR_SUBMISSION" or .attributes.appStoreState == "DEVELOPER_REJECTED" or .attributes.appStoreState == "REJECTED") | .id' <<< "$versions_json" | head -n 1)"
  year="$(date +%Y)"
  if [ -n "$editable_id" ]; then
    echo "Updating existing editable App Store version ${editable_id} to ${VERSION}..."
    payload="$(jq -nc --arg id "$editable_id" --arg v "$VERSION" --arg c "${year} Ihar Yazerski" '{
      data: {
        type: "appStoreVersions",
        id: $id,
        attributes: {versionString: $v, copyright: $c, releaseType: "AFTER_APPROVAL"}
      }
    }')"
    api PATCH "/appStoreVersions/${editable_id}" -d "$payload" > /dev/null
    VERSION_ID="$editable_id"
  else
    echo "Creating App Store version ${VERSION}..."
    payload="$(jq -nc --arg app "$APP_ID" --arg v "$VERSION" --arg c "${year} Ihar Yazerski" '{
      data: {
        type: "appStoreVersions",
        attributes: {platform: "IOS", versionString: $v, copyright: $c, releaseType: "AFTER_APPROVAL"},
        relationships: {app: {data: {type: "apps", id: $app}}}
      }
    }')"
    created="$(api POST "/appStoreVersions" -d "$payload")"
    VERSION_ID="$(jq -er '.data.id' <<< "$created")"
  fi
fi

if [ -n "${RELEASE_NOTES:-}" ]; then
  locs_json="$(api GET "/appStoreVersions/${VERSION_ID}/appStoreVersionLocalizations")"
  loc_id="$(jq -r '(.data[] | select(.attributes.locale == "en-US") | .id) // .data[0].id // empty' <<< "$locs_json")"
  if [ -n "$loc_id" ]; then
    echo "Updating What's New on localization ${loc_id}..."
    payload="$(jq -nc --arg id "$loc_id" --arg notes "$RELEASE_NOTES" '{
      data: {
        type: "appStoreVersionLocalizations",
        id: $id,
        attributes: {whatsNew: $notes}
      }
    }')"
    api PATCH "/appStoreVersionLocalizations/${loc_id}" -d "$payload" > /dev/null
  fi
fi

echo "Attaching build ${BUILD_ID} to version ${VERSION_ID}..."
attach_payload="$(jq -nc --arg build "$BUILD_ID" '{data: {type: "builds", id: $build}}')"
api PATCH "/appStoreVersions/${VERSION_ID}/relationships/build" -d "$attach_payload" > /dev/null

echo "Creating or reusing Review Submission..."
subs_json="$(api GET "/apps/${APP_ID}/reviewSubmissions?filter%5Bplatform%5D=IOS&filter%5Bstate%5D=READY_FOR_REVIEW")"
SUBMISSION_ID="$(jq -r '.data[0].id // empty' <<< "$subs_json")"
if [ -z "$SUBMISSION_ID" ]; then
  sub_payload="$(jq -nc --arg app "$APP_ID" '{
    data: {
      type: "reviewSubmissions",
      attributes: {platform: "IOS"},
      relationships: {app: {data: {type: "apps", id: $app}}}
    }
  }')"
  sub_created="$(api POST "/reviewSubmissions" -d "$sub_payload")"
  SUBMISSION_ID="$(jq -er '.data.id' <<< "$sub_created")"
fi

items_json="$(api GET "/reviewSubmissions/${SUBMISSION_ID}/items")"
already_added="$(jq -r --arg v "$VERSION_ID" '[.data[] | select(.relationships.appStoreVersion.data.id == $v)] | length' <<< "$items_json")"
if [ "$already_added" -eq 0 ]; then
  echo "Adding version ${VERSION_ID} to review submission ${SUBMISSION_ID}..."
  item_payload="$(jq -nc --arg sub "$SUBMISSION_ID" --arg v "$VERSION_ID" '{
    data: {
      type: "reviewSubmissionItems",
      relationships: {
        reviewSubmission: {data: {type: "reviewSubmissions", id: $sub}},
        appStoreVersion: {data: {type: "appStoreVersions", id: $v}}
      }
    }
  }')"
  api POST "/reviewSubmissionItems" -d "$item_payload" > /dev/null
fi

echo "Submitting review submission ${SUBMISSION_ID} to App Review..."
confirm_payload="$(jq -nc --arg id "$SUBMISSION_ID" '{
  data: {
    type: "reviewSubmissions",
    id: $id,
    attributes: {submitted: true}
  }
}')"
api PATCH "/reviewSubmissions/${SUBMISSION_ID}" -d "$confirm_payload" > /dev/null

echo "Submitted clipsync ${VERSION} (${BUILD_NUMBER}) to App Store Review (submission ${SUBMISSION_ID})."
