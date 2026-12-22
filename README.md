# nwatch

Get one desktop notification when a package or version reaches your Nixpkgs branch.

On Linux with [Flakes enabled](https://nix.dev/concepts/flakes.html#running-commands), check the Hyprland version without saving a watch:

```sh
nix run github:assembledev/nwatch -- probe hyprland
```

The first check can take several minutes while Nix fetches Nixpkgs.

## Watch a package

[Set up hourly checks](#set-up-hourly-checks) or use `nix shell github:assembledev/nwatch` for manual checks.

Watch for Hyprland 0.58.0 or later:

```console
$ nwatch add hyprland '>=0.58.0'
#1  hyprland: 0.57.2   watching for >=0.58.0
    nixos-unstable (x86_64-linux)
```

`add` checks immediately.
If the version is already available, nwatch prints it instead of saving a watch.
Omit the version to watch for the package itself.

`add` and `probe` check `nixos-unstable` for your local system by default.
Pass `--branch` or `--system` before the package name to override either.

| Command | Action |
| --- | --- |
| `nwatch list` | Show saved results offline. |
| `nwatch check` | Check all watches now. |
| `nwatch check 1` | Check only watch `#1`. |
| `nwatch rm 1` | Cancel watch `#1`. |

nwatch removes the watch once your desktop accepts the notification.

## Set up hourly checks

Add `inputs.nwatch.url = "github:assembledev/nwatch";` to your flake.
Choose one module to install nwatch and enable its systemd user timer.

<details>
<summary>NixOS</summary>

Pass `specialArgs = { inherit inputs; };` to `nixpkgs.lib.nixosSystem`.
Replace `alice` with your username.

```nix
{ inputs, pkgs, ... }:
let
  nwatch = inputs.nwatch.packages.${pkgs.stdenv.hostPlatform.system}.default;
in
{
  environment.systemPackages = [ nwatch ];
  systemd.packages = [ nwatch ];
  systemd.user.timers.nwatch = {
    wantedBy = [ "timers.target" ];
    unitConfig.ConditionUser = "alice";
  };
}
```

For checks every 15 minutes, add `timerConfig.OnCalendar = [ "" "*:0/15" ];` inside the timer.
The empty string clears the hourly schedule.

</details>

<details>
<summary>Home Manager</summary>

Pass `extraSpecialArgs = { inherit inputs; };` to `homeManagerConfiguration`.
If you use the NixOS module for Home Manager, set `home-manager.extraSpecialArgs` instead.
Set `Timer.OnCalendar` to your preferred schedule.

```nix
{ inputs, pkgs, ... }:
let
  nwatch = inputs.nwatch.packages.${pkgs.stdenv.hostPlatform.system}.default;
in
{
  home.packages = [ nwatch ];
  systemd.user.packages = [ nwatch ];
  systemd.user.timers.nwatch = {
    Timer.OnCalendar = "hourly";
    Timer.Persistent = true;
    Install.WantedBy = [ "timers.target" ];
  };
}
```

</details>

## Build and test

Run `direnv allow` in the repository to load the Go toolchain.

```sh
go build .
go test ./...
```
