"""Fetches the two SyncNet files at a pinned revision. They are the very files of the Oxford site download_model.sh uses: checked byte for byte
(SHA-256) against them on 2026-12-09, and checked here again."""
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

# the copies in the Hugging Face repository of LatentSync 1.5 (the Oxford site is plain http and has no revision)
PINS = {
    "repo": ("ByteDance/LatentSync-1.5", "32a20d29aead0498e3e885e90dbbe8027da1b61b"),
    "sha256": {
        "auxiliary/syncnet_v2.model": "961e8696f888fce4f3f3a6c3d5b3267cf5b343100b238e79b2659bff2c605442",
        "auxiliary/sfd_face.pth": "d54a87c2b7543b64729c9a25eafd188da15fd3f6e02f0ecec76ae1b30d86c491",
    },
}

if f.is_done("syncnet", PINS):
    f.log("syncnet: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["repo"]
f.hf(repo, rev, "syncnet", allow=list(PINS["sha256"]))
for path, want in PINS["sha256"].items():
    f.need(f"syncnet/{path}")
    got = f.sha256(f"syncnet/{path}")
    if got != want:
        f.log(f"{path}: SHA-256 {got} is not the expected {want}")
        sys.exit(1)
f.finish("syncnet", PINS)
