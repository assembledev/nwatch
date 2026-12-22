# nwatch

Check whether a package or version has reached your nixpkgs branch.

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

Exit codes: `0` match, `1` missing or too old, `2` error.

## Development

With Nix flakes and [direnv](https://direnv.net/) enabled:

```sh
direnv allow
go build .
go test ./...
./nwatch probe hello
```
