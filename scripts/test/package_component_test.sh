#!/usr/bin/env bash
# Tests of scripts/package-component.sh with a fake tree of build outputs and sources: what each archive holds, the CUDA runtime only for
# cuda builds, the fragment with the hash, the guard that refuses (and deletes) a bad archive, and that the notices written are the ones
# the manifest names.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in tar gzip shasum sha256sum patchelf; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
for t in unzip du; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
PKG="$TEST_REPO/scripts/package-component.sh"
W="$T_DIR/w"; mkdir -p "$W"
B="$W/bin"; S="$W/third_party"; C="$W/cuda"; SV="$W/services"
f() { mkdir -p "$(dirname "$1")"; printf '%s' "${2:-x}" >"$1"; }

# the builds' outputs
f "$B/sd"; f "$B/sd.exe"; f "$B/acestep/ace-lm"; f "$B/acestep/ace-synth"; f "$B/acestep/ace-server"; f "$B/acestep/libggml.so.1"
f "$B/ace-lm"; f "$B/ace-synth"; f "$B/ace-server"; f "$B/whisper-cli"; f "$B/demucs"
f "$B/audiocpp/audiocpp_cli"; f "$B/audiocpp/audiocpp_server"; f "$B/audiocpp_cli"; f "$B/audiocpp_server"
# the sources' licence files
f "$S/stable-diffusion.cpp/LICENSE" MIT; f "$S/stable-diffusion.cpp/ggml/LICENSE" MIT; f "$S/stable-diffusion.cpp/thirdparty/libwebp/COPYING" BSD
f "$S/stable-diffusion.cpp/thirdparty/libwebm/LICENSE.TXT" BSD; f "$S/acestep.cpp/LICENSE" MIT; f "$S/acestep.cpp/ggml/LICENSE" MIT
for l in LICENSE external/ggml/LICENSE external/cJSON/LICENSE external/cpp-httplib/LICENSE external/libyaml/License external/lz4/LICENSE external/sentencepiece/LICENSE \
         external/utf8proc/LICENSE.md external/audio.cpp-server-frontends/LICENSE docs/model_licenses.md; do f "$S/audio.cpp/$l" Apache; done
f "$S/whisper.cpp/LICENSE" MIT; f "$S/demucs.cpp/LICENSE" MIT; f "$S/demucs.cpp/vendor/eigen/COPYING.MPL2" MPL; f "$S/demucs.cpp/vendor/libnyquist/LICENSE" BSD
# a CUDA toolkit
for l in lib64/libcudart.so.12.8.90 lib64/libcublas.so.12.8.4 lib64/libcublasLt.so.12.8.4 lib64/libcufft.so.11.3.3.83 lib64/libcufftw.so.11.3.3.83 bin/cudart64_12.dll bin/cublas64_12.dll bin/cublasLt64_12.dll bin/cufft64_11.dll; do f "$C/$l"; done
# the published services
for s in heartmula diffrhythm2 lionclap videovision triposr; do f "$SV/$s/$s-service.dll"; done

OUT="$W/out"
pack() { out="$(bash "$PKG" "$@" --bin "$B" --src "$S" --cuda "$C" --services "$SV" --out "$OUT" 2>&1)"; st=$?; }
members() { tar -tzf "$OUT/$1.tar.gz" | sed 's#^\./##' | grep -v '/$' | sort | tr '\n' ' '; }
ALL_NOTICES=""
note() { ALL_NOTICES+="$(tar -tzf "$OUT/$1.tar.gz" | sed 's#^\./##' | grep '^LICENSES/')"$'\n'; }

pack sd --system linux --arch x64 --variant cuda
assert_status "sd linux cuda" 0 "$st"
m="$(members sd-linux-x64-cuda)"
assert_contains "the program" "$m" "sd "
assert_contains "the CUDA runtime beside it" "$m" "libcudart.so.12.8.90"
assert_contains "cuBLAS" "$m" "libcublasLt.so.12.8.4"
assert_not_contains "no cuFFT: sd does not use it (it is about 280 MB)" "$m" "libcufft"
assert_contains "the EULA" "$m" "LICENSES/NVIDIA-CUDA-EULA.txt"
assert_contains "the notice of the engine" "$m" "LICENSES/stable-diffusion.cpp.txt"
assert_contains "and of its libraries" "$m" "LICENSES/libwebp.txt"
frag="$(cat "$OUT/sd-linux-x64-cuda.fragment.json")"
sum="$(shasum -a 256 "$OUT/sd-linux-x64-cuda.tar.gz" | cut -d' ' -f1)"
assert_contains "the fragment has the SHA-256" "$frag" "\"sha256\":\"$sum\""
assert_contains "and the file name" "$frag" "\"file\":\"sd-linux-x64-cuda.tar.gz\""
assert_contains "and the key of the manifest" "$frag" "\"id\":\"sd\",\"system\":\"linux\",\"arch\":\"x64\",\"variant\":\"cuda\""
note sd-linux-x64-cuda

pack sd --system windows --arch x64 --variant cuda
assert_status "sd windows cuda" 0 "$st"
m="$(members sd-windows-x64-cuda)"
assert_contains "sd.exe" "$m" "sd.exe "
assert_contains "the Windows runtime" "$m" "cudart64_12.dll"
assert_not_contains "not the Linux program" "$m" " sd "

pack sd --system linux --arch x64 --variant cpu
assert_status "sd cpu" 0 "$st"
m="$(members sd-linux-x64-cpu)"
assert_not_contains "no CUDA library in a cpu build" "$m" "cuda"
assert_not_contains "and no EULA" "$m" "EULA"

pack acestep --system linux --arch x64 --variant cuda
assert_status "acestep" 0 "$st"
m="$(members acestep-linux-x64-cuda)"
assert_contains "its programs and libraries" "$m" "acestep/ace-lm"
assert_contains "the CUDA runtime beside them" "$m" "acestep/libcudart.so.12.8.90"
assert_contains "its notice" "$m" "LICENSES/acestep.cpp.txt"
note acestep-linux-x64-cuda

pack audiocpp --system linux --arch x64 --variant cuda
assert_status "audiocpp" 0 "$st"
m="$(members audiocpp-linux-x64-cuda)"
assert_contains "its programs" "$m" "audiocpp/audiocpp_cli"
assert_contains "the server too" "$m" "audiocpp/audiocpp_server"
assert_contains "the CUDA runtime beside them" "$m" "audiocpp/libcudart.so.12.8.90"
assert_contains "and cuFFT, which audio.cpp links" "$m" "audiocpp/libcufft.so.11.3.3.83"
assert_not_contains "but not the cuFFT of the C++ interface it does not use" "$m" "libcufftw"
assert_contains "its notice" "$m" "LICENSES/audio.cpp.txt"
assert_contains "and the notices of what it vendors" "$m" "LICENSES/cpp-httplib.txt"
note audiocpp-linux-x64-cuda

pack whisper-cli --system macos --arch arm64 --variant cpu
assert_status "whisper" 0 "$st"
assert_contains "whisper's notice" "$(members whisper-cli-macos-arm64-cpu)" "LICENSES/whisper.cpp.txt"
note whisper-cli-macos-arm64-cpu
pack demucs --system macos --arch arm64 --variant cpu
assert_status "demucs on macOS" 0 "$st"
m="$(members demucs-macos-arm64-cpu)"
assert_contains "Eigen's notice" "$m" "LICENSES/eigen.txt"
assert_contains "libomp's notice, linked statically on macOS" "$m" "LICENSES/libomp.txt"
note demucs-macos-arm64-cpu
pack demucs --system linux --arch x64 --variant cpu
assert_not_contains "no libomp notice on Linux" "$(members demucs-linux-x64-cpu)" "libomp"

for s in heartmula diffrhythm2 lionclap videovision triposr; do
    pack "$s" --system windows --arch x64 --variant managed
    assert_status "$s" 0 "$st"
    assert_contains "$s holds the service" "$(members $s-windows-x64-managed)" "$s-service.dll"
    assert_contains "$s holds its licence" "$(members $s-windows-x64-managed)" "LICENSES/$s.txt"
    note "$s-windows-x64-managed"
done
pack heartmula --system windows --arch x64 --variant cuda
assert_status "a service is only published as managed" 1 "$st"

# CUDA_PATH on Windows has spaces (C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA\v12.8): the runtime is found all the same
SPACED="$T_DIR/Program Files/NVIDIA GPU Computing Toolkit/CUDA/v12.8"
for l in bin/cudart64_12.dll bin/cublas64_12.dll bin/cublasLt64_12.dll; do f "$SPACED/$l"; done
out="$(bash "$PKG" sd --system windows --arch x64 --variant cuda --bin "$B" --src "$S" --cuda "$SPACED" --services "$SV" --out "$OUT" 2>&1)"; st=$?
assert_status "a CUDA folder with spaces in its path" 0 "$st"
m="$(members sd-windows-x64-cuda)"
assert_contains "cudart is found there" "$m" "cudart64_12.dll"
assert_contains "and cuBLAS" "$m" "cublasLt64_12.dll"
assert_not_contains "no piece of the path became a file" "$m" "Program"

# --- what it refuses ---------------------------------------------------------------------------------------------------------------------------
rm -rf "$C"
pack sd --system linux --arch x64 --variant cuda
assert_status "a cuda build with no CUDA toolkit" 1 "$st"
assert_contains "says what is missing" "$out" "CUDA runtime"
pack nothing --system linux --arch x64 --variant cpu
assert_status "an unknown component" 1 "$st"
f "$SV/triposr/weights.safetensors"
pack triposr --system linux --arch x64 --variant managed
assert_status "a model in the folder is refused by the guard" 1 "$st"
assert_contains "the guard names it" "$out" "weights.safetensors"
assert_eq "and the archive is not kept" "" "$(ls "$OUT"/triposr-linux-x64-managed.* 2>/dev/null)"
pack sd --system plan9 --arch x64 --variant cpu
assert_status "a bad system" 2 "$st"

# --- the notices written are the ones the manifest names ---------------------------------------------------------------------------------------
for n in $(grep -o '"notice": "LICENSES/[^"]*"' "$TEST_REPO/internal/components/components.json" | sed 's/.*"\(LICENSES\/[^"]*\)"/\1/' | sort -u); do
    case "$n" in LICENSES/heartmula.txt|LICENSES/diffrhythm2.txt|LICENSES/lionclap.txt|LICENSES/videovision.txt|LICENSES/triposr.txt) continue ;; esac
    assert_contains "the manifest's $n is written by the script" "$ALL_NOTICES" "$n"
done

cleanup_sandbox
pass_summary
