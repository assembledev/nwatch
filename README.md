# nwatch

Get a desktop notification when a package or version reaches your nixpkgs branch.

## Install

On Linux with Nix flakes enabled, [configure NixOS or Home Manager](#automatic-checks)
or add nwatch to your profile:

```sh
nix profile add github:assembledev/nwatch
```

To try it without installing:

```sh
nix run github:assembledev/nwatch -- probe hello
```

For alerts, [enable automatic checks](#automatic-checks) or run `nwatch check` yourself.

## Probe once

```console
$ nwatch probe hyprland '>=0.55.0'
hyprland: 0.57.2 satisfies >=0.55.0
nixos-unstable@23bf3288d87f (x86_64-linux)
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
#1  hyprland: 0.57.2   watching for >=0.58.0
    nixos-unstable (x86_64-linux)
$ nwatch add edgepad
#2  edgepad: watch added
    nixos-unstable (x86_64-linux)
$ nwatch list
    PACKAGE    WANTED     ON BRANCH   CHECKED
#1  hyprland   >=0.58.0   0.57.2      12m ago
#2  edgepad    any        not found   12m ago
    nixos-unstable (x86_64-linux)
$ nwatch check
#1  hyprland:  0.57.2 → 0.58.1   notified
#2  edgepad:   not found
    nixos-unstable@74c871c5e93a (x86_64-linux)
$ nwatch rm 2
#2  edgepad: watch removed
```

`add` takes the same arguments as `probe`. If the target already matches,
it prints the result without creating a watch or sending a notification.
Adding a target you're already watching returns its existing ID.
If the lookup fails temporarily, `add` saves the watch with the error and exits 2.

Run `nwatch check` to refresh all watches, or `nwatch check 1` for just #1.
An arrow compares the last two versions seen on the branch. A package
appearing for the first time shows up as `new`.

When a target matches, `check` sends a desktop notification with
`notify-send` (libnotify) and removes the watch once the desktop accepts it.

> **hyprland on nixos-unstable**\
> 0.57.2 → 0.58.1  (wanted >=0.58.0)\
> x86_64-linux at `74c871c5e93a`

If delivery fails, the watch stays active. The next `check` retries only
if the target still matches. An unchanged branch needs no new Nix
evaluation unless the previous lookup failed.

`check` exits 0 even if you're still waiting. If a lookup or notification
fails, it finishes the other checks and exits 2.

`list` reads the last results offline. Watches live in
`$XDG_STATE_HOME/nwatch/watches.json` (default: `~/.local/state/nwatch/watches.json`).

## Automatic checks

The optional systemd user timer runs `nwatch check` hourly. If you miss a
check while logged out, it catches up once when your user manager starts.
Use one of the setups below.

For NixOS or Home Manager, add `inputs.nwatch.url = "github:assembledev/nwatch";`
to your flake. With `inputs` in scope, bind the package in your module's
`let` block:

```nix
nwatch = inputs.nwatch.packages.${pkgs.stdenv.hostPlatform.system}.default;
```

### NixOS

Replace `alice` with your username.

```nix
environment.systemPackages = [ nwatch ];
systemd.packages = [ nwatch ];
systemd.user.timers.nwatch = {
  wantedBy = [ "timers.target" ];
  unitConfig.ConditionUser = "alice";
};
```

For checks every 15 minutes, add `timerConfig.OnCalendar = [ "" "*:0/15" ];`
inside the timer. The empty string clears the hourly schedule.

### Home Manager

Set `Timer.OnCalendar` to your preferred schedule.

```nix
home.packages = [ nwatch ];
systemd.user.packages = [ nwatch ];
systemd.user.timers.nwatch = {
  Timer.OnCalendar = "hourly";
  Timer.Persistent = true;
  Install.WantedBy = [ "timers.target" ];
};
```

### Nix profile

After installing with `nix profile add`:

```sh
systemctl --user enable --now nwatch.timer
```

If systemd can't find the units, link them from your profile first:

```sh
systemctl --user link ~/.nix-profile/share/systemd/user/nwatch.{service,timer}
```

## Development

With Nix flakes and [direnv](https://direnv.net/) enabled:

```sh
direnv allow
go build .
go test ./...
./nwatch probe hello
```
