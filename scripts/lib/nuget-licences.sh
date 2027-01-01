#!/usr/bin/env bash
# scripts/lib/nuget-licences.sh <published folder> <LICENSES folder>
#
# The licence texts of every NuGet package and runtime pack a published .NET program carries, as its *.deps.json lists them: the files the package brings
# (LICENSE, NOTICE, third-party notices) and, for one that only names a licence, that licence's text with the package's own copyright line. It fails when
# a package is left without a text. Used by scripts/package-component.sh.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PUB="${1:?published folder}"; OUT="${2:?LICENSES folder}"
CACHE="${NUGET_PACKAGES:-$HOME/.nuget/packages}"
fail() { echo "nuget-licences: $*" >&2; exit 1; }

shopt -s nullglob
deps=("$PUB"/*.deps.json)
(( ${#deps[@]} > 0 )) || fail "$PUB has no *.deps.json: it is not a published .NET program"

# "Name/Version" of the entries of "libraries" that are packages or runtime packs
list="$(cat "${deps[@]}" | tr -d '\r' | awk '
    /"libraries"[[:space:]]*:/ { lib = 1; next }
    lib && /^[[:space:]]*"[^"\/]+\/[^"]+"[[:space:]]*:[[:space:]]*\{/ { split($0, q, "\""); key = q[2]; next }
    lib && /"type"[[:space:]]*:[[:space:]]*"(package|runtimepack)"/ { if (key != "") print key; key = "" }
    lib && /"runtimes"[[:space:]]*:/ { lib = 0 }' | sort -u)"
[[ -n "$list" ]] || fail "${deps[0]} lists no package"

tag() { sed -n "s:.*<$1[^>]*>\(.*\)</$1>.*:\1:p" "$2" | head -1; }
mkdir -p "$OUT"
while IFS=/ read -r name version; do
    id="$(echo "${name#runtimepack.}" | tr 'A-Z' 'a-z')"
    dir="$CACHE/$id/$(echo "$version" | tr 'A-Z' 'a-z')"
    [[ -d "$dir" ]] || fail "$name $version is in the program and not in the NuGet cache ($dir)"
    specs=("$dir"/*.nuspec)
    (( ${#specs[@]} > 0 )) || fail "$name $version has no nuspec"
    got=0
    for f in "$dir"/*; do
        [[ -f "$f" ]] || continue
        case "$(basename "$f" | tr 'A-Z' 'a-z')" in
            licen[cs]e* | copying* | notice* | third*party*notice* | thirdpartynotice*)
                cp "$f" "$OUT/nuget-$id-$(basename "$f" | sed 's/\.[Tt][Xx][Tt]$//').txt"; got=1 ;;
        esac
    done
    if (( ! got )); then
        spdx="$(sed -n 's:.*<license type="expression">\(.*\)</license>.*:\1:p' "${specs[0]}" | head -1)"
        holder="$(tag copyright "${specs[0]}")"
        [[ -n "$holder" ]] || holder="Copyright (c) $(tag authors "${specs[0]}")"
        [[ "$holder" != "Copyright (c) " ]] || fail "$name $version names no copyright holder"
        case "$spdx" in
            MIT) body="$HERE/licences/MIT-body.txt" ;;
            BSD-3-Clause) body="$HERE/licences/BSD-3-Clause-body.txt" ;;
            Apache-2.0) body="$HERE/licences/Apache-2.0.txt" ;;
            *) fail "$name $version brings no licence file and its licence ('$spdx') has no text here" ;;
        esac
        { printf '%s %s (%s)\n%s\n\n' "$name" "$version" "$spdx" "$holder"; cat "$body"; } >"$OUT/nuget-$id.txt"
    fi
done <<<"$list"
