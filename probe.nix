{
  rev,
  system,
  targets,
}:
let
  source = builtins.fetchTree {
    type = "github";
    owner = "NixOS";
    repo = "nixpkgs";
    inherit rev;
  };
  target = if system == "" then builtins.currentSystem else system;
  pkgs = import source {
    system = target;
    config.allowUnfree = true;
    overlays = [ ];
  };
  inherit (pkgs) lib;
  requests = builtins.fromJSON targets;
  probe =
    {
      package,
      minimum ? "",
      ...
    }:
    let
      pkg = lib.attrByPath (lib.splitString "." package) null pkgs;
      found = pkg != null && builtins.seq pkg.drvPath true;
      version = if found && builtins.isString (pkg.version or null) then pkg.version else null;
    in
    if pkg != null && !lib.isDerivation pkg then
      { invalid = "not a package"; }
    else if found && minimum != "" && (version == null || version == "") then
      { invalid = "no version to compare"; }
    else
      {
        system = target;
        inherit found version;
        match = found && (minimum == "" || builtins.compareVersions version minimum >= 0);
      };

  # Force lazy fields inside tryEval so a thrown drvPath only fails its own watch.
  tryProbe =
    request:
    let
      value = probe request;
      attempt = builtins.tryEval (builtins.deepSeq value value);
    in
    if attempt.success then attempt.value else { invalid = "evaluation failed for ${target}"; };
in
{
  # Preserve Nix's diagnostic when there are no other results to protect.
  result = builtins.seq lib (
    map (if builtins.length requests == 1 then probe else tryProbe) requests
  );
}
