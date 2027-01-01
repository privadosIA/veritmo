#!/usr/bin/env bash
# scripts/build-dashboard.sh
#
# Builds dashboard-full, the only dashboard the Veritmo release carries, from dashboards-labs at the commit written in web/DASHBOARD_COMMIT, and
# lays it out as it goes in a release: <out>/web/dashboard-full/ with a VERSION file that holds that commit. It is for the release workflow and
# for whoever packs a release: the user of Veritmo never runs it and never needs Node.
#
#   bash scripts/build-dashboard.sh --out dist/bundle                    # clones dashboards-labs at the pinned commit
#   bash scripts/build-dashboard.sh --src ../angular/dashboards-labs --out dist/bundle   # uses a checkout that is at the pinned commit
#
# Environment: DASHBOARDS_REPO (default https://github.com/privadosIA/dashboards-labs.git), SKIP_INSTALL=1 (the checkout already has its
# node_modules: no `npm ci`).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
REPO="${DASHBOARDS_REPO:-https://github.com/privadosIA/dashboards-labs.git}"
SRC=""; OUT=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --src) SRC="${2:?--src needs a folder}"; shift 2 ;;
        --out) OUT="${2:?--out needs a folder}"; shift 2 ;;
        -h|--help) sed -n '2,15p' "$0"; exit 0 ;;
        *) echo "[build-dashboard] unknown option: $1" >&2; exit 2 ;;
    esac
done
[[ -n "${OUT}" ]] || { echo "[build-dashboard] give --out <folder>" >&2; exit 2; }

COMMIT="$(tr -d '[:space:]' <"${ROOT}/web/DASHBOARD_COMMIT")"
[[ "${COMMIT}" =~ ^[0-9a-f]{40}$ ]] || { echo "[build-dashboard] web/DASHBOARD_COMMIT must hold a 40-character commit" >&2; exit 2; }
for tool in git node npm; do
    command -v "${tool}" >/dev/null || { echo "[build-dashboard] ${tool} is needed to build the dashboard (the user of Veritmo does not need it)" >&2; exit 1; }
done

if [[ -z "${SRC}" ]]; then
    TMP="$(mktemp -d)"
    trap 'rm -rf "${TMP}"' EXIT
    SRC="${TMP}/dashboards-labs"
    git init -q "${SRC}"
    git -C "${SRC}" remote add origin "${REPO}"
    git -C "${SRC}" fetch -q --depth 1 origin "${COMMIT}" || { echo "[build-dashboard] cannot fetch ${COMMIT} from ${REPO}" >&2; exit 1; }
    git -C "${SRC}" checkout -q --detach FETCH_HEAD
fi
HAVE="$(git -C "${SRC}" rev-parse HEAD 2>/dev/null || true)"
[[ "${HAVE}" == "${COMMIT}" ]] || { echo "[build-dashboard] ${SRC} is at ${HAVE:-nothing}, not at the commit of web/DASHBOARD_COMMIT (${COMMIT})" >&2; exit 1; }

# Only the published dashboard of dashboards-labs goes in a release: some sections of dashboard-full are never published, and neither are the other dashboards or the
# compression service. A checkout that holds another dashboard or names the service is not the published one, whatever commit
# it is at: refuse it here, before anything is built. The sections are not listed in this public file: scripts/check-bundle.sh looks for them in the built
# dashboard when it is given their marks (CHECK_BUNDLE_MARKS).
#   (a) apps/ holds nothing but dashboard-full (the other dashboards are apps/<name> of another branch), and the way to make more is not there either:
#       templates/dashboard and the generator of dashboards, scripts/new-dashboard.mjs and its test (scripts/generate-client.mjs is the API client's, it stays);
#   (b) no text file outside node_modules, .git and dist names the compression service (any case; its two names are spelled in pieces below, because
#       this file is public and the public text does not say them).
OTHERS=()
if [[ -d "${SRC}/apps" ]]; then
    for d in "${SRC}"/apps/* "${SRC}"/apps/.[!.]*; do
        [[ -e "${d}" && "$(basename "${d}")" != "dashboard-full" ]] && OTHERS+=("apps/$(basename "${d}")")
    done
fi
for rel in templates/dashboard scripts/new-dashboard.mjs scripts/new-dashboard.test.mjs; do
    [[ -e "${SRC}/${rel}" ]] && OTHERS+=("${rel}")
done
if [[ ${#OTHERS[@]} -gt 0 ]]; then
    echo "[build-dashboard] ${SRC} holds other dashboards (${OTHERS[*]}): apps/ must hold dashboard-full only, and there is no template or generator of dashboards." >&2
    echo "[build-dashboard] pin web/DASHBOARD_COMMIT to a commit of the published branch of dashboards-labs and use a checkout of it." >&2
    exit 1
fi
NAMED="$(grep -rIil -e ctx''press -e llm''lingua --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=dist "${SRC}" 2>/dev/null | head -5 || true)"
if [[ -n "${NAMED}" ]]; then
    echo "[build-dashboard] ${SRC} names the compression service in:" >&2
    sed "s|^${SRC}/|    |" <<<"${NAMED}" >&2
    echo "[build-dashboard] pin web/DASHBOARD_COMMIT to a commit of the published branch of dashboards-labs and use a checkout of it." >&2
    exit 1
fi

# absolute paths: the build runs from the checkout
SRC="$(cd "${SRC}" && pwd)"
mkdir -p "${OUT}"
OUT="$(cd "${OUT}" && pwd)"
cd "${SRC}"
[[ "${SKIP_INSTALL:-0}" == 1 ]] || npm ci --no-audit --no-fund
rm -rf "${SRC}/dist/dashboard-full"   # what an earlier build left must not be taken for this one
npx ng build dashboard-full --configuration production
# the application builder writes the site to dist/dashboard-full/browser when it also builds a server, and to dist/dashboard-full when it does not
BUILT=""
for c in "${SRC}/dist/dashboard-full/browser" "${SRC}/dist/dashboard-full"; do
    [[ -f "${c}/index.html" ]] && { BUILT="${c}"; break; }
done
[[ -n "${BUILT}" ]] || { echo "[build-dashboard] the build left no index.html under ${SRC}/dist/dashboard-full" >&2; exit 1; }

DEST="${OUT}/web/dashboard-full"
rm -rf "${DEST}"
mkdir -p "${DEST}"
cp -R "${BUILT}/." "${DEST}/"
# the licences of what the site bundles go inside it: Angular leaves them beside the site, where the copy above does not reach
node "${SCRIPT_DIR}/lib/dashboard-licences.mjs" "${SRC}" "${DEST}" "${SRC}/dist/dashboard-full/3rdpartylicenses.txt"
printf '%s\n' "${COMMIT}" >"${DEST}/VERSION"
echo "[build-dashboard] ✓  ${DEST} (dashboards-labs ${COMMIT:0:12})"
bash "${SCRIPT_DIR}/check-bundle.sh" "${OUT}"
