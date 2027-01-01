#!/usr/bin/env bash
# scripts/package-component.sh
#
# Packs what a build left in bin/ (or what get-services.sh --publish-dir published) into the archive of a components release, with the
# licences of everything inside, and records its hash for the manifest. The workflow (.github/workflows/components.yml) runs it after
# each build; docs/COMPONENTS.md says what each archive holds.
#
#   bash scripts/package-component.sh <id> --system linux|windows|macos --arch x64|arm64 --variant cuda|vulkan|metal|cpu|managed --out <dir>
#        [--bin <dir>]       where the build installed its programs (default: bin/)
#        [--services <dir>]  where get-services.sh --publish-dir put the services (default: services/; for the .NET services only)
#        [--src <dir>]       where the sources were cloned, for their licence files (default: third_party/)
#        [--cuda <dir>]      the CUDA toolkit, for the runtime libraries of a cuda build (default: $CUDA_PATH, or /usr/local/cuda)
#
# For the .NET services the licence files come from $VERITMO_SERVICES_SRC (default: dotnet/), like in scripts/get-services.sh.
# <id> is a component of the manifest: sd, acestep, audiocpp, whisper-cli, demucs, heartmula, diffrhythm2, lionclap, videovision, triposr.
# It writes <out>/<id>-<system>-<arch>-<variant>.tar.gz and <out>/<id>-<system>-<arch>-<variant>.fragment.json (the file, its SHA-256
# and size: what `veritmo components assemble` reads), then runs scripts/check-components.sh on the archive and fails if it refuses it.
# The notices it writes are the ones the manifest names (internal/components/components.json), under LICENSES/.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
usage() { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; }

ID="${1:-}"; [[ -n "$ID" && "$ID" != -* ]] || { usage >&2; exit 2; }; shift
SYSTEM=""; ARCH=""; VARIANT=""; OUT=""; BIN="$HERE/bin"; SERVICES="$HERE/services"; SRC="$HERE/third_party"; CUDA="${CUDA_PATH:-/usr/local/cuda}"
while [[ $# -gt 0 ]]; do
    case "$1" in
        --system) SYSTEM="${2:?}"; shift 2 ;;
        --arch) ARCH="${2:?}"; shift 2 ;;
        --variant) VARIANT="${2:?}"; shift 2 ;;
        --out) OUT="${2:?}"; shift 2 ;;
        --bin) BIN="${2:?}"; shift 2 ;;
        --services) SERVICES="${2:?}"; shift 2 ;;
        --src) SRC="${2:?}"; shift 2 ;;
        --cuda) CUDA="${2:?}"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "package-component: unknown option '$1'" >&2; usage >&2; exit 2 ;;
    esac
done
case "$SYSTEM" in linux|windows|macos) ;; *) echo "package-component: --system is linux, windows or macos" >&2; exit 2 ;; esac
case "$ARCH" in x64|arm64) ;; *) echo "package-component: --arch is x64 or arm64" >&2; exit 2 ;; esac
case "$VARIANT" in cuda|vulkan|metal|cpu|managed) ;; *) echo "package-component: --variant is cuda, vulkan, metal, cpu or managed" >&2; exit 2 ;; esac
[[ -n "$OUT" ]] || { echo "package-component: --out is needed" >&2; exit 2; }

EXE=""; [[ "$SYSTEM" == windows ]] && EXE=".exe"
NAME="${ID}-${SYSTEM}-${ARCH}-${VARIANT}"
STAGE="$(mktemp -d "${TMPDIR:-/tmp}/package-component.XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$STAGE/LICENSES" "$OUT"

fail() { echo "package-component: $*" >&2; exit 1; }
need_file() { [[ -f "$1" ]] || fail "$1 is not there ($2)"; }
# notice NAME FILE: a licence file of what is inside, as LICENSES/NAME
notice() { need_file "$2" "the licence of ${ID}"; cp "$2" "$STAGE/LICENSES/$1"; }
# the first match of a glob, or fail
first() { local f; for f in "$@"; do [[ -e "$f" ]] && { echo "$f"; return 0; }; done; return 1; }

# the texts of the code that comes in a source tree without its licence file, kept here
UP="$HERE/scripts/lib/licences/upstream"
# ggml compiles llamafile's matrix kernels (MIT, its text in the file's header) into every engine that carries it
ggml_extras() { notice llamafile-sgemm.txt "$UP/llamafile-sgemm.txt"; }

# all_in SOURCE SKIP...: fails when the source of an engine vendors code with a licence that did not go in and is not declared as not compiled, so a
# newer version that brings another library cannot be published without its text. SKIP are patterns of paths in SOURCE.
all_in() {
    local root="$1" f s n; shift
    while IFS= read -r f; do
        f="${f#./}"
        for s in "$@"; do [[ "$f" == $s ]] && continue 2; done
        for n in "$STAGE"/LICENSES/*; do cmp -s "$root/$f" "$n" && continue 2; done
        fail "$f carries a licence that does not go into ${ID}: add it with notice, or declare it as not compiled"
    done < <(cd "$root" && find . -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'notice*' \) \
                 \( -path '*/thirdparty/*' -o -path '*/vendor/*' -o -path '*/external/*' -o -path '*/ggml/*' \) ! -path '*/.git/*' | sort)
}

# --- what goes in, per component ---------------------------------------------------------------------------------------------------
# the source of the .NET services: dotnet/ of this repository, or the checkouts of their own repositories (VERITMO_SERVICES_SRC, as for
# scripts/get-services.sh); the public repository has no dotnet/
SVC_SRC="${VERITMO_SERVICES_SRC:-$HERE/dotnet}"
LIBDIR="$STAGE"   # where the runtime libraries of the build go: beside its programs
case "$ID" in
    sd)
        need_file "$BIN/sd${EXE}" "run scripts/build-sd.sh"; cp "$BIN/sd${EXE}" "$STAGE/sd${EXE}"
        notice stable-diffusion.cpp.txt "$SRC/stable-diffusion.cpp/LICENSE"
        notice ggml.txt "$SRC/stable-diffusion.cpp/ggml/LICENSE"
        notice libwebp.txt "$SRC/stable-diffusion.cpp/thirdparty/libwebp/COPYING"
        notice libwebm.txt "$SRC/stable-diffusion.cpp/thirdparty/libwebm/LICENSE.TXT"
        # and the rest of what it vendors in thirdparty/
        notice oniguruma.txt "$SRC/stable-diffusion.cpp/thirdparty/oniguruma/COPYING"
        notice utf8proc.txt "$SRC/stable-diffusion.cpp/thirdparty/utf8proc/LICENSE.md"
        notice darts-clone.txt "$SRC/stable-diffusion.cpp/thirdparty/LICENSE.darts_clone.txt"
        notice nlohmann-json.txt "$UP/nlohmann-json.txt"
        notice zip.txt "$UP/zip.txt"
        # the attention kernels that ggml compiles into the CUDA builds
        notice sageattention.txt "$SRC/stable-diffusion.cpp/ggml/src/ggml-cuda/sageattention/LICENSE"
        ggml_extras
        all_in "$SRC/stable-diffusion.cpp" ;;
    acestep)
        [[ -d "$BIN/acestep" ]] || fail "$BIN/acestep is not there (run scripts/build-acestep.sh)"
        mkdir -p "$STAGE/acestep"; cp -RP "$BIN/acestep/." "$STAGE/acestep/"
        for p in ace-lm ace-synth ace-server; do [[ -e "$BIN/$p" ]] && cp -P "$BIN/$p" "$STAGE/$p"; done
        LIBDIR="$STAGE/acestep"
        notice acestep.cpp.txt "$SRC/acestep.cpp/LICENSE"
        notice ggml.txt "$SRC/acestep.cpp/ggml/LICENSE"
        notice cpp-httplib.txt "$SRC/acestep.cpp/vendor/cpp-httplib/LICENSE"
        notice yyjson.txt "$UP/yyjson.txt"
        ggml_extras
        all_in "$SRC/acestep.cpp" ;;
    audiocpp)
        [[ -d "$BIN/audiocpp" ]] || fail "$BIN/audiocpp is not there (run scripts/build-audiocpp.sh)"
        mkdir -p "$STAGE/audiocpp"; cp -RP "$BIN/audiocpp/." "$STAGE/audiocpp/"
        for p in audiocpp_cli audiocpp_server; do [[ -e "$BIN/$p" ]] && cp -P "$BIN/$p" "$STAGE/$p"; done
        LIBDIR="$STAGE/audiocpp"
        # what is compiled into the two programs: audio.cpp (Apache-2.0) and the code it vendors
        notice audio.cpp.txt "$SRC/audio.cpp/LICENSE"
        notice ggml.txt "$SRC/audio.cpp/external/ggml/LICENSE"
        notice cJSON.txt "$SRC/audio.cpp/external/cJSON/LICENSE"
        notice cpp-httplib.txt "$SRC/audio.cpp/external/cpp-httplib/LICENSE"
        notice libyaml.txt "$SRC/audio.cpp/external/libyaml/License"
        notice lz4.txt "$SRC/audio.cpp/external/lz4/LICENSE"
        notice sentencepiece.txt "$SRC/audio.cpp/external/sentencepiece/LICENSE"
        notice utf8proc.txt "$SRC/audio.cpp/external/utf8proc/LICENSE.md"
        notice audio.cpp-server-frontends.txt "$SRC/audio.cpp/external/audio.cpp-server-frontends/LICENSE"
        notice audio.cpp-model-licenses.md "$SRC/audio.cpp/docs/model_licenses.md"
        # what sentencepiece vendors in turn, and the tokenizer taken from llama.cpp
        for l in absl darts_clone esaxx protobuf-lite; do
            notice "sentencepiece-$l.txt" "$SRC/audio.cpp/external/sentencepiece/third_party/$l/LICENSE"
        done
        notice llama.cpp.txt "$UP/llama.cpp.txt"
        ggml_extras
        # miniaudio (public domain) comes with the frontends and is not in the two programs
        all_in "$SRC/audio.cpp" 'external/audio.cpp-server-frontends/external/miniaudio/*' ;;
    whisper-cli)
        need_file "$BIN/whisper-cli${EXE}" "run scripts/get-whisper.sh --build"; cp "$BIN/whisper-cli${EXE}" "$STAGE/whisper-cli${EXE}"
        notice whisper.cpp.txt "$SRC/whisper.cpp/LICENSE"
        ggml_extras
        all_in "$SRC/whisper.cpp" ;;
    demucs)
        need_file "$BIN/demucs${EXE}" "run scripts/get-demucs.sh --build"; cp "$BIN/demucs${EXE}" "$STAGE/demucs${EXE}"
        notice demucs.cpp.txt "$SRC/demucs.cpp/LICENSE"
        notice eigen.txt "$SRC/demucs.cpp/vendor/eigen/COPYING.MPL2"
        notice eigen-BSD.txt "$SRC/demucs.cpp/vendor/eigen/COPYING.BSD"
        notice eigen-Apache.txt "$SRC/demucs.cpp/vendor/eigen/COPYING.APACHE"
        notice libnyquist.txt "$SRC/demucs.cpp/vendor/libnyquist/LICENSE"
        # the codecs libnyquist compiles in, all of them BSD: their notice has to travel with the program
        for l in libFLAC libogg libvorbis opus opusfile wavpack musepack; do notice "$l.txt" "$UP/$l.txt"; done
        [[ "$SYSTEM" == macos ]] && notice libomp.txt "$HERE/scripts/lib/licences/LLVM-OpenMP-LICENSE.txt"
        # not compiled: the Python original, the tests, the benchmarks and Eigen's MINPACK part; COPYING.README only says which licence is where; minimp3
        # is CC0; libnyquist's COPYING repeats its LICENSE
        all_in "$SRC/demucs.cpp" 'vendor/demucs/*' 'vendor/googletest/*' 'vendor/eigen/bench/*' 'vendor/eigen/COPYING.MINPACK' 'vendor/eigen/COPYING.README' \
            'vendor/libnyquist/third_party/minimp3/*' 'vendor/libnyquist/COPYING' ;;
    kimodo)
        for p in kmd-generate kmd-encode kimodo-embedded; do
            need_file "$BIN/$p${EXE}" "run scripts/build-kimodo.sh"; cp "$BIN/$p${EXE}" "$STAGE/$p${EXE}"
        done
        notice kimodo.cpp.txt "$SRC/kimodo.cpp/LICENSE"
        notice kimodo.cpp-NOTICE.txt "$SRC/kimodo.cpp/NOTICE"
        notice ggml.txt "$SRC/kimodo.cpp/ggml/LICENSE"
        ggml_extras
        all_in "$SRC/kimodo.cpp" ;;
    heartmula|diffrhythm2|lionclap|videovision|triposr)
        [[ -d "$SERVICES/$ID" ]] || fail "$SERVICES/$ID is not there (run scripts/get-services.sh --publish-dir $SERVICES)"
        [[ "$VARIANT" == managed ]] || fail "the .NET services are published as 'managed' (without libtorch), not '$VARIANT'"
        cp -RP "$SERVICES/$ID/." "$STAGE/"
        repo="$ID"; [[ "$ID" == lionclap ]] && repo=lion-clap; [[ "$ID" == videovision ]] && repo=video-vision
        notice "${ID}.txt" "$SVC_SRC/$repo/LICENSE"
        # the NOTICE of the port (Apache-2.0 asks for it to travel), the code it compiles in and what it is a port of
        [[ -f "$SVC_SRC/$repo/NOTICE" ]] && notice "${ID}-NOTICE.txt" "$SVC_SRC/$repo/NOTICE"
        if [[ -f "$SVC_SRC/musicgen-core/LICENSE" ]]; then
            notice musicgen-core.txt "$SVC_SRC/musicgen-core/LICENSE"
            [[ -f "$SVC_SRC/musicgen-core/NOTICE" ]] && notice musicgen-core-NOTICE.txt "$SVC_SRC/musicgen-core/NOTICE"
        fi
        case "$ID" in
            heartmula)   notice heartlib.txt "$UP/heartlib-Apache-2.0.txt" ;;
            diffrhythm2) notice DiffRhythm2-original.txt "$UP/DiffRhythm2-Apache-2.0.txt"
                         notice amphion-vocabulary.txt "$SVC_SRC/$repo/src/DiffRhythm2.Net/Text/vocab.LICENSE.txt" ;;
            lionclap)    notice LAION-CLAP.txt "$UP/LAION-CLAP-CC0-1.0.txt" ;;
            triposr)     notice TripoSR.txt "$UP/TripoSR-MIT.txt"
                         notice scikit-image.txt "$UP/scikit-image.txt" ;;
        esac
        # the pages of the API's documentation (Swagger UI), kept in the sources or inside the Swashbuckle package
        if compgen -G "$SVC_SRC/$repo/src/*/Docs/swagger-ui" >/dev/null || compgen -G "$STAGE/Swashbuckle.AspNetCore.SwaggerUI.dll" >/dev/null; then
            notice swagger-ui.txt "$UP/swagger-ui-Apache-2.0.txt"
            notice swagger-ui-NOTICE.txt "$UP/swagger-ui-NOTICE.txt"
        fi
        # the native library of the tokenizer is Rust compiled in: its package names only the licence of the .NET wrapper
        if compgen -G "$STAGE/*hf_tokenizers*" >/dev/null; then notice huggingface-tokenizers.txt "$UP/huggingface-tokenizers-Apache-2.0.txt"; fi
        # every NuGet package and runtime pack inside, as the program's own list of them says
        bash "$HERE/scripts/lib/nuget-licences.sh" "$STAGE" "$STAGE/LICENSES" || fail "a licence of a package of ${ID} is missing" ;;
    *) fail "unknown component '$ID'" ;;
esac

# --- the CUDA runtime a cuda build needs: only what NVIDIA's EULA lets us distribute (cudart, cuBLAS, cuBLASLt; cuFFT for audiocpp) ---------------------------
if [[ "$VARIANT" == cuda ]]; then
    # CUDA_PATH on Windows is C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA\v12.8: Git Bash wants it with forward slashes, and the spaces must
    # survive (every expansion below is quoted)
    if command -v cygpath >/dev/null 2>&1; then CUDA="$(cygpath -u "$CUDA")"; fi
    case "$SYSTEM" in
        windows) dirs=("$CUDA/bin"); names=('cudart64_*.dll' 'cublas64_*.dll' 'cublasLt64_*.dll') ;;
        *)       dirs=("$CUDA/lib64" "$CUDA/targets/x86_64-linux/lib"); names=('libcudart.so.12*' 'libcublas.so.12*' 'libcublasLt.so.12*') ;;
    esac
    # audio.cpp links CUDA::cufft (its CUDA iSTFT path): cuFFT is on the EULA's redistributable list too, and only that engine carries it (it is about 280 MB)
    need=3
    if [[ "$ID" == audiocpp ]]; then
        case "$SYSTEM" in windows) names+=('cufft64_*.dll') ;; *) names+=('libcufft.so.11*') ;; esac
        need=4
    fi
    shopt -s nullglob
    got=0
    for dir in "${dirs[@]}"; do
        for name in "${names[@]}"; do
            for f in "$dir"/$name; do cp -P "$f" "$LIBDIR/$(basename "$f")"; got=$((got + 1)); done
        done
    done
    shopt -u nullglob
    (( got >= need )) || fail "the CUDA runtime (cudart, cublas, cublasLt$([[ "$ID" == audiocpp ]] && echo ", cufft")) was not found under $CUDA (--cuda, or CUDA_PATH)"
    cp "$HERE/scripts/lib/licences/NVIDIA-CUDA-EULA.txt" "$STAGE/LICENSES/NVIDIA-CUDA-EULA.txt"
    # a Linux program finds the libraries beside it: its own folder is its RUNPATH
    if [[ "$SYSTEM" == linux ]] && command -v patchelf >/dev/null 2>&1; then
        while IFS= read -r f; do patchelf --set-rpath '$ORIGIN' "$f" 2>/dev/null || true; done < <(find "$STAGE" -type f \( -name 'sd' -o -name 'ace-*' -o -name 'audiocpp_*' -o -name 'libggml*.so*' \) ! -name '*.txt')
    fi
fi

# --- the archive, its fragment, and the guard ---------------------------------------------------------------------------------------------
ARCHIVE="$OUT/$NAME.tar.gz"
tar -czf "$ARCHIVE" -C "$STAGE" .
if command -v sha256sum >/dev/null 2>&1; then SUM="$(sha256sum "$ARCHIVE" | cut -d' ' -f1)"; else SUM="$(shasum -a 256 "$ARCHIVE" | cut -d' ' -f1)"; fi
SIZE="$(wc -c <"$ARCHIVE" | tr -d ' ')"
printf '{"id":"%s","system":"%s","arch":"%s","variant":"%s","file":"%s","sha256":"%s","size":%s}\n' \
    "$ID" "$SYSTEM" "$ARCH" "$VARIANT" "$NAME.tar.gz" "$SUM" "$SIZE" > "$OUT/$NAME.fragment.json"

notices=()
for f in "$STAGE"/LICENSES/*; do notices+=(--notice "LICENSES/$(basename "$f")"); done
if ! bash "$HERE/scripts/check-components.sh" "$ARCHIVE" "${notices[@]}"; then
    rm -f "$ARCHIVE" "$OUT/$NAME.fragment.json"
    fail "$NAME was refused by scripts/check-components.sh and is not kept"
fi
echo "package-component: $ARCHIVE ($SIZE bytes, sha256 $SUM)"
