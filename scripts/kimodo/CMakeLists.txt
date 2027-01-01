# The programs of the engine of the written movements (scripts/build-kimodo.sh): kimodo.cpp as it is pinned, and the one of Veritmo beside its two.
cmake_minimum_required(VERSION 3.25)
project(veritmo-kimodo LANGUAGES C CXX)
set(CMAKE_CXX_STANDARD 23)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(KIMODO_SOURCE_DIR "" CACHE PATH "The clone of kimodo.cpp, with its ggml submodule")
if(NOT EXISTS "${KIMODO_SOURCE_DIR}/CMakeLists.txt")
  message(FATAL_ERROR "KIMODO_SOURCE_DIR must be the clone of kimodo.cpp")
endif()
# Everything is linked into each program, so there is no library to find at run time. A variable, not the cache: kimodo.cpp forces the cache to ON for
# ggml, and a variable of this file comes before it, on the first configuration and on the next ones.
set(BUILD_SHARED_LIBS OFF)
set(KIMODO_BUILD_TESTS OFF CACHE BOOL "" FORCE)
add_subdirectory("${KIMODO_SOURCE_DIR}" kimodo EXCLUDE_FROM_ALL)
add_executable(kimodo-embedded kimodo-embedded.cpp)
target_link_libraries(kimodo-embedded PRIVATE kimodo)
