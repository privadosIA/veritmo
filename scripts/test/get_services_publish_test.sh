#!/usr/bin/env bash
# Tests of `scripts/get-services.sh --publish-dir` (the services of a components release) with a fake dotnet: how it publishes, that
# Stable Fast 3D is never published, that libtorch or CUDA libraries in a published folder stop it, and the list of NuGet packages.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

setup() { # [extra file the fake publish also writes]
    sandbox
    cp "$TEST_REPO/scripts/get-services.sh" "$IL_ROOT/scripts/get-services.sh"
    mkdir -p "$IL_ROOT/scripts/lib" && cp "$TEST_REPO/scripts/lib/licence-stability.sh" "$IL_ROOT/scripts/lib/licence-stability.sh"
    for t in du find; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t"; done
    local p
    for p in dotnet/heartmula/src/HeartMuLa.Net.Server/HeartMuLa.Net.Server.csproj \
             dotnet/diffrhythm2/src/DiffRhythm2.Service/DiffRhythm2.Service.csproj \
             dotnet/diffrhythm2/src/DiffRhythm2.Cli/DiffRhythm2.Cli.csproj \
             dotnet/lion-clap/src/LionClap.Service/LionClap.Service.csproj \
             dotnet/video-vision/src/VideoVision.Service/VideoVision.Service.csproj \
             dotnet/triposr/src/TripoSR.Service/TripoSR.Service.csproj \
             dotnet/stable-fast-3d/src/StableFast3D.Service/StableFast3D.Service.csproj; do
        fake_repo_file "$p" "<Project/>"
    done
    fake_repo_file dotnet/musicgen-core/Directory.Build.props '<Project><PropertyGroup><TorchSharpVersion>0.107.0</TorchSharpVersion></PropertyGroup></Project>'
    CALLS="$T_DIR/calls"; : >"$CALLS"; export CALLS
    stub dotnet 'echo "dotnet $*" >>"$CALLS"
out=""; while [[ $# -gt 0 ]]; do [[ "$1" == -o ]] && out="$2"; shift; done
mkdir -p "$out"; echo "managed" >"$out/service.dll"; echo "wrapper" >"$out/libLibTorchSharp.so"; echo "wrapper" >"$out/LibTorchSharp.dll"
[[ -n "'"${1:-}"'" ]] && echo x >"$out/'"${1:-}"'"
exit 0'
}

# --- the five services, self-contained, without a libtorch backend ----------------------------
setup
out="$(bash "$IL_ROOT/scripts/get-services.sh" --publish-dir "$T_DIR/out" --rid win-x64 2>&1)"; st=$?
assert_status "publish" 0 "$st"
calls="$(cat "$CALLS")"
assert_contains "a runtime identifier" "$calls" "-r win-x64"
assert_contains "self-contained: the runtime travels in each service" "$calls" "--self-contained true"
assert_not_contains "never framework-dependent" "$calls" "--self-contained false"
assert_contains "the backend with no libtorch" "$calls" "-p:TorchBackend=managed"
assert_not_contains "never the cuda backend" "$calls" "cuda"
for s in heartmula diffrhythm2 lionclap videovision triposr; do
    assert_eq "$s is published" "yes" "$([[ -f $T_DIR/out/$s/service.dll ]] && echo yes)"
done
assert_eq "diffrhythm2 also publishes its executable" "2" "$(grep -c 'DiffRhythm2' "$CALLS")"
assert_eq "Stable Fast 3D is not among them" "" "$(ls "$T_DIR/out" | grep -i -E 'stable|sf3d')"
assert_eq "nothing goes to bin/services" "" "$(ls "$IL_ROOT/bin/services" 2>/dev/null)"
list="$(cat "$T_DIR/out/torch-packages.txt")"
assert_contains "the list names the cpu package" "$list" "cpu              TorchSharp-cpu             0.107.0"
assert_contains "and the cuda ones" "$list" "cuda-windows     TorchSharp-cuda-windows    0.107.0"
assert_contains "the CUDA package of Linux" "$list" "TorchSharp-cuda-linux      0.107.0"
cleanup_sandbox

# --- Stable Fast 3D: never, even with the licence accepted ------------------------------------------
setup
out="$(bash "$IL_ROOT/scripts/get-services.sh" --publish-dir "$T_DIR/out" --rid linux-x64 --only stable-fast-3d --accept-licence stability-community 2>&1)"; st=$?
assert_status "Stable Fast 3D is refused" 2 "$st"
assert_contains "says why" "$out" "never published"
assert_eq "dotnet was not called" "" "$(cat "$CALLS")"
cleanup_sandbox

# --- libtorch or a CUDA library in a published folder stops it --------------------------------------
for f in libtorch_cuda.so torch_cpu.dll c10.dll libcublas.so.12 cudnn64_9.dll; do
    setup "$f"
    out="$(bash "$IL_ROOT/scripts/get-services.sh" --publish-dir "$T_DIR/out" --rid linux-x64 --only triposr 2>&1)"; st=$?
    assert_status "$f stops the publish" 1 "$st"
    assert_contains "$f is named" "$out" "$f"
    cleanup_sandbox
done
setup "libLibTorchSharp.so"
out="$(bash "$IL_ROOT/scripts/get-services.sh" --publish-dir "$T_DIR/out" --rid linux-x64 --only triposr 2>&1)"; st=$?
assert_status "the LibTorchSharp wrapper is allowed" 0 "$st"
cleanup_sandbox

# --- bad arguments ------------------------------------------------------------------------------------
setup
out="$(bash "$IL_ROOT/scripts/get-services.sh" --publish-dir "$T_DIR/out" --rid freebsd 2>&1)"; st=$?
assert_status "an unknown rid" 2 "$st"
out="$(bash "$IL_ROOT/scripts/get-services.sh" --publish-dir "$T_DIR/out" --rid linux-x64 --only nothing 2>&1)"; st=$?
assert_status "a service that does not exist" 2 "$st"
cleanup_sandbox

pass_summary
