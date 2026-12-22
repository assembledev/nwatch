# nwatch

Find out when a package or version reaches your Nixpkgs branch.

```console
$ nwatch check
#1  hyprland:  0.56.2 → 0.57.2   need >=0.58.0
#2  ghostty:   1.3.1 → 1.4.0     matched
#3  ripgrep:   15.2.0 → 16.0.0   matched
    nixos-unstable@23bf3288d87f (x86_64-linux)

$ nwatch list
    PACKAGE    WANTED     ON BRANCH   CHECKED
#1  hyprland   >=0.58.0   0.57.2      now
    nixos-unstable (x86_64-linux)
```

## Check a package once

On Linux with [Flakes enabled](https://nix.dev/concepts/flakes.html#running-commands), check the Hyprland version without saving a watch:

```console
$ nix run github:assembledev/nwatch -- probe hyprland
hyprland: 0.57.2 available
nixos-unstable@23bf3288d87f (x86_64-linux)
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

By default, `check` removes matches after writing the results to stdout.
For desktop alerts, put `{"destination":"desktop"}` in `~/.config/nwatch/config.json`.
Manual and scheduled checks then remove a watch only after the desktop accepts the notification.
After a failure, nwatch retries on the next check if the package still matches.

## Set up hourly checks

Add `inputs.nwatch.url = "github:assembledev/nwatch";` to your flake.
Choose one module to enable desktop notifications and the systemd user timer.
The service requires a notification destination so a journal entry can't clear a watch.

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
  users.users.alice.packages = [
    nwatch
    (pkgs.writeTextDir "etc/xdg/nwatch/config.json" (
      builtins.toJSON {
        destination = "desktop";
      }
    ))
  ];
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
  xdg.configFile."nwatch/config.json".text = builtins.toJSON {
    destination = "desktop";
  };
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
