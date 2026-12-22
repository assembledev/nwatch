# nwatch

One-shot alerts for the nixpkgs branch you follow.

A fix merged into `master` may still be missing from `nixos-unstable`.
nwatch is designed to notify you when your branch includes a specific PR
or commit, adds a package, or reaches a version you need.

## Development

With Nix and [direnv](https://direnv.net/) enabled in your shell, run
`direnv allow` once from the repository root. Go loads automatically
whenever you enter the checkout.

Build the CLI as `./nwatch`:

```sh
go build .
```
