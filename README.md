![Windows](https://img.shields.io/badge/Windows-0078D6?logo=windows&logoColor=white) ![macOS](https://img.shields.io/badge/macOS-000000?logo=apple&logoColor=white) ![Linux](https://img.shields.io/badge/Linux-FCC624?logo=linux&logoColor=black) ![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white) ![SDL3](https://img.shields.io/badge/SDL-3-1E4E79) ![Vulkan](https://img.shields.io/badge/Vulkan-A41E22?logo=vulkan&logoColor=white) ![Direct3D 12](https://img.shields.io/badge/Direct3D_12-107C10) ![Metal](https://img.shields.io/badge/Metal-8A8A8E?logo=apple&logoColor=white)

# classicQ

Classic-feel Quake multiplayer (QuakeWorld) with a modern renderer, written in Go.

![classicq-screenshot.webp](assets/icons/classicq-screenshot.webp)

Rendering runs on SDL_GPU: Vulkan or Direct3D 12 on Windows, Vulkan on Linux, Metal on macOS.

## Download

You'll need `pak0.pak` and `pak1.pak` from a licensed copy of Quake. Available on [Steam](https://store.steampowered.com/app/2310/Quake/), [GOG](https://www.gog.com/game/quake_the_offering), or that dusty CD from 1996.

With those in hand, grab the classicQ binary from [the releases page](https://github.com/classicq/classicq/releases) and drop the `.pak` files into `id1/`.

### macOS

Gatekeeper might claim the downloaded app is "damaged". It isn't - the app is just not notarized with Apple. Clear the quarantine flag and it runs fine:

```
xattr -cr classicq-macos-arm64.app
```

To be precise: "damaged" is Apple-speak for "nobody paid us the $99/year protection money for a certificate of not-being-damaged".

## Build from source

1. Install [Go](https://go.dev/dl/).
2. Clone the repo.
3. Run `go build -o assets/ ./cmd/cq`.
4. Drop the SDL3 library for your system from [classicq/sdl3](https://github.com/classicq/sdl3/releases) into `assets/`.

The binary (`cq`) lands in `assets/` next to the configs. Drop your `.pak` files into `assets/id1/` and run it from there. On Windows add `-ldflags -H=windowsgui` to the build to hide the console window.

## Credits

- **Quake**
  - id Software
- **ZQuake**
  - Tonik
- **FuhQuake**
  - fuh
- **Fodquake**
  - bigfoot
  - Tuna
  - Jogi
- **classicQ**
  - mg

### Tip of the hat

The entire QuakeWorld community co-created the clients above through code, maps, mods, and graphics. If you feel you've been left out, please create an issue and you'll be added to the credits.
