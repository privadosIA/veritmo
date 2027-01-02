#!/usr/bin/env bash
# Runs the tests of the shell scripts and the documentation checks.
#   bash scripts/test/run-all.sh
set -u
cd "$(dirname "${BASH_SOURCE[0]}")/../.." || exit 2
fail=0
for t in lib_test install_lib_test install_test check_docs_test install_docs_test sync_public_test get_whisper_test get_piper_test get_models_test get_services_test install_services_test music_containers_test check_image_test compose_init_test model3d_licence_test check_family_table_test check_capability_table_test install_capabilities_test build_backends_test get_services_publish_test check_toolchain_test windows_path_test with_msvc_test check_components_test check_bundle_test package_component_test lock_components_test package_release_test fetch_components_test; do
    [[ "$t" == sync_public_test && ! -f "scripts/test/$t.sh" ]] && continue   # it goes with the script it tests
    printf '%-20s ' "$t"
    bash "scripts/test/$t.sh" 2>&1 | tail -1
    [[ "${PIPESTATUS[0]}" == 0 ]] || fail=1
done
printf '%-20s ' check-docs
bash scripts/check-docs.sh || fail=1
exit "$fail"
