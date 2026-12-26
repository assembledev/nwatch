# nwatch

Find out when a package, version, pull request or commit reaches your Nixpkgs branch.

![nwatch checks three packages. Ghostty and ripgrep reach their target versions, leaving only Hyprland on the watchlist.](https://github.com/user-attachments/assets/336e867f-f5bb-4769-a751-a0dcdfc81515)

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

## Watch a pull request or commit

For fixes that don't change the package version, use a Nixpkgs PR number or commit SHA:

```sh
nwatch add --pr 606959
nwatch probe --branch master --commit d1a683c7e1fc
```

`add` and `probe` show the PR title or commit subject so you can verify the target.
They default to `nixos-unstable`, use GitHub directly and don't take `--system`.

A PR can be `open`, `merged` (waiting for the target branch), or `on branch` (matched).
If a watched PR closes without merging, it stays listed as `closed` in case it reopens.

A match requires the PR's merge commit or the specified SHA (7–40 hex digits) in the branch history.
Cherry-picks with a different SHA don't count.

## Notifications

By default, `check` removes matches after writing the results to stdout.
To receive desktop notifications, put `{"destination":"desktop"}` in `~/.config/nwatch/config.json`.

For [ntfy](https://docs.ntfy.sh/publish/), use this configuration instead:

```json
{
  "destination": "ntfy",
  "ntfy": {
    "server": "https://ntfy.example.com",
    "topic": "nwatch",
    "tokenFile": "/run/secrets/ntfy-token"
  }
}
```

Subscribe to the same topic in your ntfy client. `tokenFile` points to a file containing an access token. Relative paths start at the directory containing `config.json`. Omit `tokenFile` for anonymous publishing.

Manual and scheduled checks remove a watch only after the destination accepts the notification.
If delivery fails, nwatch retries on the next check.

## Set up hourly checks

Add `inputs.nwatch.url = "github:assembledev/nwatch";` to your flake.
The timer requires a notification destination. For ntfy, pass the [ntfy settings](#notifications) to `builtins.toJSON` instead. Use a quoted string for `tokenFile` to keep the token out of the Nix store.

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
