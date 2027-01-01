#!/usr/bin/env bash
# scripts/check-bundle.sh <folder | archive.tar.gz | archive.zip>
#
# The guard of the release bundle: a release carries web/dashboard-full/ and ONLY that dashboard, built from the commit recorded in
# web/DASHBOARD_COMMIT of this repository.
#   - web/ holds exactly one dashboard, named dashboard-full, with an index.html
#   - its VERSION file holds the commit of web/DASHBOARD_COMMIT
#   - it does not name the compression service (any case): a release has no such service
#   - with CHECK_BUNDLE_MARKS=<file>, it holds none of the marks of that file (one extended regular expression per line, `#` starts a comment).
#     A release carries the published dashboard of dashboards-labs only, and some sections are never published. Their marks are not listed in this
#     file: scripts/publish-github.sh gives them when it checks the dashboard of a release.
# Exit 0: fine; 1: not fine (it says what); 2: bad usage (also a CHECK_BUNDLE_MARKS file that is missing or has no mark).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PIN="${DASHBOARD_COMMIT_FILE:-${SCRIPT_DIR}/../web/DASHBOARD_COMMIT}"
TARGET="${1:-}"
[[ -n "${TARGET}" && -e "${TARGET}" ]] || { echo "usage: check-bundle.sh <folder | archive.tar.gz | archive.zip>" >&2; exit 2; }

MARKS=""
if [[ -n "${CHECK_BUNDLE_MARKS:-}" ]]; then
    [[ -f "${CHECK_BUNDLE_MARKS}" ]] || { echo "check-bundle: ${CHECK_BUNDLE_MARKS} (CHECK_BUNDLE_MARKS) is missing" >&2; exit 2; }
    # an empty line would match everything: only the lines that say something are marks
    while IFS= read -r line || [[ -n "${line}" ]]; do
        line="${line%$'\r'}"
        [[ "${line}" =~ ^[[:space:]]*(#|$) ]] || MARKS="${MARKS:+${MARKS}|}${line}"
    done <"${CHECK_BUNDLE_MARKS}"
    [[ -n "${MARKS}" ]] || { echo "check-bundle: ${CHECK_BUNDLE_MARKS} (CHECK_BUNDLE_MARKS) holds no mark" >&2; exit 2; }
fi

DIR="${TARGET}"
if [[ -f "${TARGET}" ]]; then
    TMP="$(mktemp -d)"
    trap 'rm -rf "${TMP}"' EXIT
    case "${TARGET}" in
        *.tar.gz|*.tgz) tar -xzf "${TARGET}" -C "${TMP}" ;;
        *.zip) unzip -q "${TARGET}" -d "${TMP}" ;;
        *) echo "check-bundle: ${TARGET} is neither a folder, a .tar.gz nor a .zip" >&2; exit 2 ;;
    esac
    DIR="${TMP}"
fi
# an archive may hold everything under one top folder (veritmo-0.1.0/web/...)
if [[ ! -d "${DIR}/web" ]]; then
    for c in "${DIR}"/*/; do [[ -d "${c}web" ]] && DIR="${c%/}" && break; done
fi

# What the built dashboard must not name: the compression service. Case does not matter.
# the two names are spelled in pieces: this file is public, and the public text does not say them
PRIVATE_MARKS='ctx''press|llm''lingua'

fail=0
bad() { echo "check-bundle: $*" >&2; fail=1; }

[[ -d "${DIR}/web" ]] || { bad "there is no web/ folder"; exit 1; }
dashboards=()
for d in "${DIR}"/web/*/; do [[ -d "$d" ]] && dashboards+=("$(basename "$d")"); done
if [[ ${#dashboards[@]} -ne 1 || "${dashboards[0]:-}" != "dashboard-full" ]]; then
    bad "web/ must hold exactly one dashboard, dashboard-full; it holds: ${dashboards[*]:-nothing}"
fi
if [[ -d "${DIR}/web/dashboard-full" ]]; then
    [[ -f "${DIR}/web/dashboard-full/index.html" ]] || bad "web/dashboard-full has no index.html"
    [[ -s "${DIR}/web/dashboard-full/3rdpartylicenses.txt" ]] || bad "web/dashboard-full has no 3rdpartylicenses.txt (the licences of what the site bundles)"
    want="$(tr -d '[:space:]' <"${PIN}" 2>/dev/null || true)"
    have="$(tr -d '[:space:]' <"${DIR}/web/dashboard-full/VERSION" 2>/dev/null || true)"
    [[ -n "${have}" ]] || bad "web/dashboard-full/VERSION is missing"
    [[ -z "${have}" || "${have}" == "${want}" ]] || bad "web/dashboard-full/VERSION is ${have}, web/DASHBOARD_COMMIT says ${want}"
    if grep -rIliE -e "${PRIVATE_MARKS}" "${DIR}/web/dashboard-full" >/dev/null 2>&1; then
        bad "web/dashboard-full names the compression service; the release carries the public dashboard only:"
        grep -rIioE -e ".{0,40}(${PRIVATE_MARKS}).{0,40}" "${DIR}/web/dashboard-full" 2>/dev/null | head -8 | sed 's/^/    /' >&2 || true
    fi
    if [[ -n "${MARKS}" ]] && grep -rIqE -e "${MARKS}" "${DIR}/web/dashboard-full" 2>/dev/null; then
        bad "web/dashboard-full holds a section that is never published:"
        { grep -rIohE -e "${MARKS}" "${DIR}/web/dashboard-full" 2>/dev/null | sort -u | sed 's/^/    /' >&2; } || true
    fi
fi
# a release archive (it holds the lock of the components) carries the licence texts of what is inside the program
if [[ -f "${DIR}/components.lock" ]]; then
    [[ -s "${DIR}/licences/go/go.txt" ]] || bad "the archive has no licences/ folder (scripts/collect-licences.sh)"
    compgen -G "${DIR}/licences/fonts/*.txt" >/dev/null || bad "the archive has no licence of its fonts (licences/fonts/)"
fi
[[ ${fail} -eq 0 ]] && echo "check-bundle: ${TARGET} holds dashboard-full (${have:0:12}) and nothing else"
exit "${fail}"
