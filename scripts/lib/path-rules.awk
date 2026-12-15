# scripts/lib/path-rules.awk
#
# What no published package may hold, as one set of rules for check-image.sh (the layers of a Docker image) and check-components.sh
# (the archives of a components release). Input: one regular file per line, "<size in bytes><TAB><path>". Output: one line per file
# that breaks a rule, "  <label>: /<path> (<MB>): <reason>"; nothing when the package is clean.
#
#   awk -v label="layer 3" -v modelbin=10485760 -v big=209715200 -v chrome=0 -f path-rules.awk listing.txt
#
# A file is refused when it is
#   - a model: .gguf, .safetensors, .ckpt, .pt, .pth, .onnx, or .bin over `modelbin` bytes;
#   - any regular file over `big` bytes that is not a library (libre: .so, .so.N and .a by default; the archives of a components release
#     also allow .dll, .lib and .dylib, which they set with -v libre=...);
#   - of Stable Fast 3D (a path with stable-fast-3d or sf3d), whose licence has conditions;
#   - Chrome for Testing (a path with chrome-linux64, chrome-win64 or chrome-mac), unless chrome=1: its terms are then recorded as
#     allowing redistribution (see docs/IMAGES.md).
BEGIN {
    if (libre == "") libre = "\\.(so(\\.[0-9]+)*|a)$"
}
{
    size = $1 + 0
    path = $0; sub(/^[^\t]*\t/, "", path)
    low = tolower(path)
    why = ""
    if (low ~ /\.(gguf|safetensors|ckpt|pt|pth|onnx)$/) why = "a model file"
    else if (low ~ /\.bin$/ && size > modelbin) why = "a .bin file over " int(modelbin / 1048576) " MB"
    else if (size > big && low !~ libre) why = "a file over " int(big / 1048576) " MB"
    if (low ~ /(stable-fast-3d|sf3d)/) why = (why == "" ? "" : why "; ") "part of Stable Fast 3D"
    if (chrome != 1 && low ~ /chrome-(linux64|win64|mac)/) why = (why == "" ? "" : why "; ") "Chrome for Testing, whose terms are not recorded as allowing redistribution"
    if (why != "") printf "  %s: /%s (%.1f MB): %s\n", label, path, size / 1048576, why
}
