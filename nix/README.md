# Yukino with Nix

Run these commands from the repository root with Nix commands and flakes enabled. The [flake](../flake.nix) supports `x86_64-linux`, `aarch64-linux` and `aarch64-darwin`. Docker is optional.

## Choose a package

| Output             | Run without installing             | Build without a result symlink       |
| ------------------ | ---------------------------------- | ------------------------------------ |
| Node CLI (default) | `nix run . -- --version`           | `nix build --no-link -L .#yukino`    |
| Go CLI             | `nix run .#yukino-go -- --version` | `nix build --no-link -L .#yukino-go` |

Both packages expose `bin/yukino`. Install one with `nix profile add .#yukino` or `nix profile add .#yukino-go`. Use [separate profiles](#check-the-flake-and-both-packaged-clis) to compare both installations without a name collision. Version and help checks work without provider credentials. For a live session, follow the [first-run guide](../README.md#quick-start).

## Build inputs

The default flake output packages `@yukino.js/yukino` with Node.js 24 and the pnpm version pinned in the root `package.json`. The [TypeScript recipe](./yukino.nix) takes the CLI sources from `packages/yukino` and the workspace lockfile, fetches the CLI dependency graph, and installs the CLI's production dependencies into the Nix output. The desktop app, MCP server, and documentation site are outside this build.

The [Go recipe](./yukino-go.nix) builds `apps/yukino/cmd/yukino` with the pinned nixpkgs Go toolchain and its standard cgo configuration. It replaces the committed browser assets with a fresh bundle from the TypeScript build before compiling the executable. The Go binary and the Nix package read the release version from [LATEST](../apps/yukino/LATEST). A clean Git archive contains all inputs needed for both builds.

Use `nix flake check --no-write-lock-file` to build the Go check and its Node dependency on the current system. The Docker workflow below repeats the checks against a committed revision.

## Native runtime checks

The Node derivation installs the locked production graph offline, including the target-specific sharp and libvips packages and the matching WebAssembly fallback. Its installation check imports the packaged SDK, starts the image worker, converts a one-pixel GIF to PNG and checks the output dimensions. It also forces the JavaScript Grep worker to search an installed file without bundled or system ripgrep and runs a pipeline through the installed `just-bash` helper with an empty PATH.

The Go derivation copies the shared browser assets and uses Go image codecs at runtime. To add a cgo dependency, declare its headers and libraries in the Go recipe and verify the resulting runtime references. A shell’s compiler variables do not configure the isolated Nix build.

Run `nix build --no-link -L .#yukino` to isolate the Node build, then `nix build --no-link -L .#yukino-go` to include the Go executable. If the worker fails to load, check the target architecture, optional packages and dynamic library search paths. A fixed-output hash failure occurs earlier during dependency fetching. Follow [Refresh package hashes](#refresh-package-hashes) for that case.

## Start the Compose service

For an isolated Linux check, use Docker with the Compose plugin. Run the following sections in one host shell so `compose_file` and `checkout_dir` remain available. Save the following service in a separate Compose file. It enables flakes and mounts a workspace at `/workspace`.

```yaml
services:
  nix:
    image: nixos/nix:2.36.0@sha256:746280551ddc1c72177d1a597c05eacac86dfaa18d5d649bf86411278bcd5470
    profiles: [tools]
    stdin_open: true
    tty: true
    working_dir: /workspace
    environment:
      NIX_CONFIG: |
        extra-experimental-features = nix-command flakes
    volumes:
      - ./volumes/nix/workspace:/workspace
```

Set `compose_file` to your Compose file and run these commands from the Yukino checkout on the host. Targeting `nix` explicitly activates its profile. The first build can download the locked nixpkgs input, toolchain, and npm packages. Subsequent runs in the same container can reuse its Nix store.

```bash
compose_file="$HOME/yukino-nix/docker-compose.yml"
docker compose -f "$compose_file" up -d --no-deps nix
docker compose -f "$compose_file" exec -T nix nix --version
docker compose -f "$compose_file" exec -T nix uname -m
```

## Copy the checkout into the container

The workspace bind mount is relative to the Compose file. Stream a committed revision into a fresh directory to keep the validation independent of the host checkout and its `node_modules`. Replace `HEAD` with the revision you want to test if needed. This excludes staged and unstaged changes. A local `nix build` on the working tree includes edits to tracked files.

```bash
checkout_dir=$(docker compose -f "$compose_file" exec -T nix mktemp -d /tmp/yukino-nix.XXXXXX)
git archive --format=tar HEAD |
  docker compose -f "$compose_file" exec -T nix tar -xf - -C "$checkout_dir"
```

## Check the flake and both packaged CLIs

The flake check builds the Go package on the current system, including the TypeScript package it uses for browser assets. It runs Go argument, invocation, streaming output and embedded browser tests. Each package compares `yukino --version` with its package version and runs `yukino --help`. The commands below also exercise the flake apps and install each executable in its own temporary profile. They run without provider credentials.

```bash
docker compose -f "$compose_file" exec -T -w "$checkout_dir" nix sh -ec '
  nix flake check --no-write-lock-file
  nix build --no-link --no-write-lock-file .
  nix run --no-write-lock-file . -- --version
  nix run --no-write-lock-file . -- --help
  nix build --no-link --no-write-lock-file .#yukino-go
  nix run --no-write-lock-file .#yukino-go -- --version
  nix run --no-write-lock-file .#yukino-go -- --help

  profile_dir=$(mktemp -d /tmp/yukino-profile.XXXXXX)
  trap '\''rm -rf "$profile_dir"'\'' EXIT
  nix profile add --profile "$profile_dir/profile" --no-write-lock-file .#yukino
  "$profile_dir/profile/bin/yukino" --version
  nix profile add --profile "$profile_dir/go" --no-write-lock-file .#yukino-go
  "$profile_dir/go/bin/yukino" --version

  nix flake check --all-systems --no-build --no-write-lock-file
'
```

The build and CLI runs cover the container's architecture. The last command evaluates the package and app outputs for `aarch64-linux`, `x86_64-linux`, and `aarch64-darwin`. To rebuild and compare against the existing store output on the current architecture, run `nix build --rebuild --no-link .` inside the copied checkout.

## Run the TypeScript CLI workspace checks

Use `nix develop` to put Node.js and pnpm on `PATH`. The build environment sets pnpm to offline mode, so unset `pnpm_config_offline` to allow the source install to populate its cache. Run this on the freshly copied workspace. The filter selects the CLI and its workspace dependencies, along with shared root tooling. The desktop app's Electron install step is outside this command.

```bash
docker compose -f "$compose_file" exec -T -w "$checkout_dir" nix \
  nix develop --no-write-lock-file . --command bash -ec '
    unset pnpm_config_offline
    export HUSKY=0
    pnpm --filter "@yukino.js/yukino..." install --frozen-lockfile
    NODE_OPTIONS=--max-old-space-size=8192 pnpm --filter @yukino.js/yukino check:fix
  '
```

The frozen lockfile is shared with the workspace. The CLI pipeline runs type checking, formatting, ESLint fixes, the CLI and remote browser builds, and unit tests. Give Docker enough memory for the 8 GiB Node heap and the rest of the build. Formatting and lint fixes write to the container copy. When finished, remove that copy and leave the service available for the next validation.

```bash
docker compose -f "$compose_file" exec -T nix rm -rf -- "$checkout_dir"
```

## Diagnose a build failure

| Symptom                                      | Check first                                                                                                                           |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| A new input is missing in Docker             | Confirm the file is in the archived commit with `git ls-tree -r HEAD --name-only`.                                                    |
| A dependency fetch reports a hash mismatch   | Identify whether the failing derivation is pnpm, the CLI dependency graph or the Go vendor tree. Refresh only the corresponding hash. |
| The Node install check cannot load a worker  | Check the worker chunks, platform-specific optional packages and shared libraries in the output.                                      |
| Evaluation succeeds for another architecture | Build and run on that target before claiming runtime coverage. `--no-build` only evaluates the outputs.                               |

## Refresh package hashes

After the [workspace checks](../CONTRIBUTING.md#choose-the-checks-for-your-change), use a clean Git archive with the updated manifests and lockfile. Verify all three pnpm platform digests against `npm view @pnpm/exe.<suffix>@<version> dist.integrity`. Use the suffixes in [pnpm.nix](pnpm.nix) and the pinned workspace version.

- When Go dependencies change, regenerate the recursive vendor hash from the repository root with the pinned Go toolchain. Set `vendorHash` in [the Go recipe](./yukino-go.nix) to the output of the following commands.

  ```bash
  vendor_dir=$(mktemp -d)
  GOWORK=off go -C apps/yukino mod vendor -o "$vendor_dir/vendor"
  nix hash path "$vendor_dir/vendor"
  rm -rf -- "$vendor_dir"
  ```

- If a dependency change causes a fixed-output hash mismatch, set `pnpmDeps.hash` in [the TypeScript recipe](./yukino.nix) to `lib.fakeHash` and run `nix build --no-link .`. Replace `lib.fakeHash` with the `got:` hash from the error, then rerun the build and installation checks.
- When bumping pnpm, refresh the platform tarball hashes in [the pnpm recipe](./pnpm.nix) for the three supported systems. Rebuild to check whether the dependency hash also needs updating.
- To see build output when the service has `keep-build-log = false`, run `nix build --no-link --option keep-build-log true -L .`.
