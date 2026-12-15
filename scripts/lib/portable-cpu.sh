#!/usr/bin/env bash
# scripts/lib/portable-cpu.sh: the CPU code of a PUBLISHED build must not depend on the machine that compiled it.
#
# ggml turns GGML_NATIVE on by default (-march=native) and demucs.cpp hard-codes -march=native: a binary built on a CI runner would use its
# instructions (AVX-512 on many of them) and die with "illegal instruction" on an older CPU of a user. With PORTABLE=1 (the workflows set it)
# the builds use a fixed baseline instead: x86-64-v3 (AVX2, FMA, F16C, BMI2: Intel Haswell / AMD Zen or newer), no AVX-512; on arm64 (Apple
# Silicon) just no "native". Unset (a local build for this machine) nothing changes: native is the faster choice there.
#
# Sourced. portable_ggml_flags fills PORTABLE_FLAGS (CMake options of ggml); portable_march prints the -m flags that replace -march=native.

portable_is_x86() { case "$(uname -m)" in x86_64|amd64|AMD64|i?86) return 0 ;; *) return 1 ;; esac; }

portable_ggml_flags() {
    PORTABLE_FLAGS=()
    [[ "${PORTABLE:-0}" == 1 ]] || return 0
    PORTABLE_FLAGS=(-DGGML_NATIVE=OFF)
    if portable_is_x86; then
        PORTABLE_FLAGS+=(-DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_BMI2=ON -DGGML_AVX512=OFF)
    fi
}

portable_march() { if portable_is_x86; then echo "-mavx2 -mfma -mf16c -mbmi2"; fi; }
