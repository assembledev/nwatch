# nwatch

Check whether a package or version has reached your nixpkgs branch.

## Probe once

```console
$ nwatch probe hyprland '>=0.55.0'
✓ hyprland 0.57.2 satisfies >=0.55.0
  nixos-unstable @ 23bf3288d87f · x86_64-linux
```

`probe` checks both free and unfree packages. It defaults to
`nixos-unstable` and your local Nix system.
Omit the version to check for the package alone.

```sh
nwatch probe hello
nwatch probe --branch master --system aarch64-linux python3Packages.requests
```

Minimum versions use [Nix version ordering](https://nix.dev/manual/nix/stable/language/builtins.html#builtins-compareVersions).

Probe exit codes: `0` match, `1` missing or too old, `2` error.

## Watchlist

```console
$ nwatch add hyprland '>=0.58.0'
✓ Watching hyprland >=0.58.0 (#1)
$ nwatch list
ID  Package   Target    Available  Last checked  Branch          System
1   hyprland  >=0.58.0  0.57.2     12 min ago    nixos-unstable  x86_64-linux
$ nwatch check
✗ hyprland 0.57.2 available, need >=0.58.0
  nixos-unstable @ 23bf3288d87f · x86_64-linux
$ nwatch rm 1
✓ Removed hyprland >=0.58.0
```

`add` takes the same arguments as `probe`. It checks once and saves only
pending targets. Adding the same target again returns its existing ID.
If the lookup fails temporarily, `add` saves the watch with the error and exits 2.

`check` refreshes all watches. Use `check 1` for a single watch.
If a branch hasn't moved, only failed lookups need another Nix evaluation.
Matches stay on the list until you remove them.

`check` exits 0 even if you're still waiting. If a lookup fails, it finishes
the other checks and exits 2.

`list` reads the last results offline. Watches live in
`$XDG_STATE_HOME/nwatch/watches.json` (default: `~/.local/state/nwatch/watches.json`).

## Development

With Nix flakes and [direnv](https://direnv.net/) enabled:

```sh
direnv allow
go build .
go test ./...
./nwatch probe hello
```
