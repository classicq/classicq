# Shaders

Sources are the .hlsl files. The client embeds the precompiled blobs from
compiled/ (shaders.go); blobs are committed because neither the build nor
CI compiles HLSL.

Recompiling needs shadercross from
https://github.com/libsdl-org/SDL_shadercross (current blobs built with
3.0.0). Per file, from this directory:

    shadercross x.frag.hlsl -o compiled/x.frag.spv    # also .dxil and .msl

All three formats must exist or the build breaks. A different shadercross
version rewrites every blob, so recompile one shader at a time.

SDL_GPU register conventions: fragment textures/samplers tN/sN in space2,
cbuffer b0 in space3; vertex cbuffer b0 in space1. Entry point: main.
New shaders also need a loadShader + pipeline hookup in
internal/render/device.go.
