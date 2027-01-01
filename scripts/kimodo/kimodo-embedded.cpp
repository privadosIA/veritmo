// A small program of Veritmo over the C API of kimodo.cpp, for a card too small for the text encoder: kmd-encode turns the sentence into its
// embedding on the processor and this one loads the motion model once, on the card, and makes one motion for each seed.
//
//   kimodo-embedded MOTION.gguf EMBEDDING.f32 FRAMES STEPS SEED DIR [SEED DIR ...]
//
// Each motion is written as kmd-generate writes it (root_positions.f32 and local_rotations_xyzw.f32 in its DIR) and said with a line "OK".
#include <kimodo/kimodo_capi.h>

#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <string>
#include <vector>

namespace {
bool write_f32(const std::filesystem::path &path, const float *values, size_t count) {
    std::ofstream out(path, std::ios::binary | std::ios::trunc);
    out.write(reinterpret_cast<const char *>(values), static_cast<std::streamsize>(count * sizeof(float)));
    return static_cast<bool>(out);
}
}

int main(int argc, char **argv) {
    if (argc < 7 || (argc - 5) % 2 != 0) {
        std::fprintf(stderr, "usage: %s MOTION.gguf EMBEDDING.f32 FRAMES STEPS SEED DIR [SEED DIR ...]\n", argv[0]);
        return 2;
    }
    std::vector<float> values(4096);
    std::ifstream in(argv[2], std::ios::binary);
    if (!in.read(reinterpret_cast<char *>(values.data()), static_cast<std::streamsize>(values.size() * sizeof(float)))) {
        std::fprintf(stderr, "cannot read the embedding %s\n", argv[2]);
        return 1;
    }
    char err[512] = {0};
    kimodo_model *model = kimodo_model_load(argv[1], nullptr, nullptr, nullptr, err, sizeof err);
    if (!model) {
        std::fprintf(stderr, "load: %s\n", err);
        return 1;
    }
    const kimodo_embedding embedding{values.data(), 4096};
    for (int i = 5; i < argc; i += 2) {
        kimodo_generation_options options{sizeof(kimodo_generation_options), std::strtoull(argv[i], nullptr, 10),
                                          static_cast<uint32_t>(std::atoi(argv[3])), static_cast<uint32_t>(std::atoi(argv[4])), 2.F, 2.F};
        kimodo_motion *motion = kimodo_generate_embedding(model, &embedding, &options, err, sizeof err);
        if (!motion) {
            std::fprintf(stderr, "generate: %s\n", err);
            return 1;
        }
        const std::filesystem::path dir = argv[i + 1];
        std::filesystem::create_directories(dir);
        const auto frames = static_cast<size_t>(kimodo_motion_frames(motion));
        const auto joints = static_cast<size_t>(kimodo_motion_joints(motion));
        const bool written = write_f32(dir / "root_positions.f32", kimodo_motion_root_positions(motion), frames * 3) &&
                             write_f32(dir / "local_rotations_xyzw.f32", kimodo_motion_local_rotations_xyzw(motion), frames * joints * 4);
        kimodo_motion_free(motion);
        if (!written) {
            std::fprintf(stderr, "cannot write the motion in %s\n", argv[i + 1]);
            return 1;
        }
        std::printf("OK\n");
        std::fflush(stdout);
    }
    kimodo_model_free(model);
    return 0;
}
