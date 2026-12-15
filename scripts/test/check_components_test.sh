#!/usr/bin/env bash
# Tests of scripts/check-components.sh with small archives: a model, Stable Fast 3D, Chrome, a missing LICENSES/ or notice, and the NVIDIA
# libraries outside the CUDA EULA's list are refused and named; a clean archive passes. Nothing leaves the sandbox.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in tar gzip unzip zip; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
CHECK="$TEST_REPO/scripts/check-components.sh"
A="$T_DIR/a"
# pack NAME FILE...: an archive of the files, each "path" or "path=content", under a fresh folder
pack() {
    local name="$1"; shift; rm -rf "$A"; mkdir -p "$A"
    local f path content
    for f in "$@"; do
        path="${f%%=*}"; content="x"; [[ "$f" == *=* ]] && content="${f#*=}"
        mkdir -p "$A/$(dirname "$path")"; printf '%s' "$content" >"$A/$path"
    done
    tar -czf "$T_DIR/$name.tar.gz" -C "$A" .
    echo "$T_DIR/$name.tar.gz"
}
check() { out="$(bash "$CHECK" "$@" 2>&1)"; st=$?; }

# --- a clean archive: the engine, its notice, the CUDA runtime and cuBLAS with the EULA's text -------------------------------------
f="$(pack clean bin/sd LICENSES/stable-diffusion.cpp.txt LICENSES/NVIDIA-CUDA-EULA.txt bin/libcudart.so.12 bin/libcublas.so.12 bin/libcublasLt.so.12)"
check "$f" --notice LICENSES/stable-diffusion.cpp.txt
assert_status "a clean archive passes" 0 "$st"
assert_contains "says it is clean" "$out" "is clean"

# the same on Windows: cudart64_12.dll, cublas64_12.dll, cublasLt64_12.dll
f="$(pack win bin/sd.exe LICENSES/stable-diffusion.cpp.txt LICENSES/NVIDIA-CUDA-EULA.txt bin/cudart64_12.dll bin/cublas64_12.dll bin/cublasLt64_12.dll)"
check "$f" --notice LICENSES/stable-diffusion.cpp.txt
assert_status "the Windows libraries of the list pass" 0 "$st"

# an archive with no NVIDIA library needs no EULA
f="$(pack cpu bin/whisper-cli LICENSES/whisper.cpp.txt)"
check "$f" --notice LICENSES/whisper.cpp.txt
assert_status "a CPU archive passes" 0 "$st"

# --- a model, Stable Fast 3D, Chrome ----------------------------------------------------------------------------------------------
f="$(pack model bin/sd LICENSES/a.txt models/x.safetensors)"
check "$f"
assert_status "a model fails" 1 "$st"
assert_contains "names it" "$out" "/models/x.safetensors"
f="$(pack sf3d bin/sd LICENSES/a.txt stable-fast-3d/service.dll)"
check "$f"
assert_status "Stable Fast 3D fails" 1 "$st"
assert_contains "names it" "$out" "Stable Fast 3D"
f="$(pack chrome bin/sd LICENSES/a.txt chrome-win64/chrome.exe)"
check "$f"
assert_status "Chrome fails" 1 "$st"
assert_contains "names it" "$out" "Chrome for Testing"
f="$(pack bigbin bin/sd LICENSES/a.txt "data/w.bin=0123456789abcdef")"
MODEL_BIN_BYTES=8 check "$f"
assert_status "a .bin over the limit fails" 1 "$st"
f="$(pack bigfile bin/sd LICENSES/a.txt "data/blob.dat=0123456789abcdef" "bin/libok.so.1=0123456789abcdef")"
BIG_FILE_BYTES=8 check "$f"
assert_status "a big file that is not a library fails" 1 "$st"
assert_contains "names the file" "$out" "/data/blob.dat"
assert_not_contains "but not the library" "$out" "libok.so.1"

assert_contains "a components archive may hold a program up to 300 MB (sd with CUDA weighs about 240 MB)" "$(grep '^BIG_FILE_BYTES' "$CHECK")" "314572800"

# --- licences -----------------------------------------------------------------------------------------------------------------------
f="$(pack nolic bin/sd)"
check "$f"
assert_status "no LICENSES/ fails" 1 "$st"
assert_contains "says so" "$out" "has no LICENSES/ folder"
f="$(pack emptylic bin/sd "LICENSES/a.txt=")"
check "$f"
assert_status "an empty LICENSES/ fails" 1 "$st"
f="$(pack nonotice bin/sd LICENSES/other.txt)"
check "$f" --notice LICENSES/stable-diffusion.cpp.txt
assert_status "a notice that is not there fails" 1 "$st"
assert_contains "names the notice" "$out" "LICENSES/stable-diffusion.cpp.txt is not in the archive"

# --- NVIDIA's libraries ---------------------------------------------------------------------------------------------------------------
f="$(pack cudnn bin/sd LICENSES/a.txt LICENSES/NVIDIA-CUDA-EULA.txt bin/libcudart.so.12 bin/libcudnn.so.9)"
check "$f"
assert_status "cuDNN is not in the list" 1 "$st"
assert_contains "names it" "$out" "/bin/libcudnn.so.9"
assert_not_contains "the runtime is fine" "$out" "libcudart"
f="$(pack cudnnwin bin/sd.exe LICENSES/a.txt LICENSES/NVIDIA-CUDA-EULA.txt bin/cudnn64_9.dll bin/nccl.dll bin/nvcuda.dll)"
check "$f"
assert_status "cuDNN, NCCL and the driver on Windows" 1 "$st"
assert_contains "cudnn64_9.dll" "$out" "cudnn64_9.dll"
assert_contains "nccl.dll" "$out" "nccl.dll"
assert_contains "nvcuda.dll" "$out" "nvcuda.dll"
f="$(pack driver bin/sd LICENSES/a.txt LICENSES/NVIDIA-CUDA-EULA.txt bin/libcuda.so.1)"
check "$f"
assert_status "libcuda comes with the driver, not with us" 1 "$st"
f="$(pack noeula bin/sd LICENSES/a.txt bin/libcudart.so.12)"
check "$f"
assert_status "NVIDIA libraries without the EULA fail" 1 "$st"
assert_contains "says what is missing" "$out" "NVIDIA-CUDA-EULA.txt"

# --- zip, and archives it cannot read -------------------------------------------------------------------------------------------------
if command -v zip >/dev/null 2>&1 && command -v unzip >/dev/null 2>&1; then
    pack z bin/sd LICENSES/a.txt models/x.gguf >/dev/null
    (cd "$A" && zip -qr "$T_DIR/z.zip" .)
    check "$T_DIR/z.zip"
    assert_status "a zip is read too" 1 "$st"
    assert_contains "and its model named" "$out" "/models/x.gguf"
fi
printf 'not an archive' >"$T_DIR/broken.tar.gz"
check "$T_DIR/broken.tar.gz"
assert_status "an archive it cannot read fails closed" 2 "$st"
check "$T_DIR/nothing.tar.gz"
assert_status "a missing file" 2 "$st"
printf 'x' >"$T_DIR/a.rar"
check "$T_DIR/a.rar"
assert_status "an unknown format" 2 "$st"
check
assert_status "no argument" 2 "$st"

cleanup_sandbox
pass_summary
