{
  rev,
  system,
  attr,
  minimum,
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
  pkg = lib.attrByPath (lib.splitString "." attr) null pkgs;
  found = pkg != null && builtins.seq pkg.drvPath true;
  version = if found && builtins.isString (pkg.version or null) then pkg.version else null;
in
{
  result =
    if pkg != null && !lib.isDerivation pkg then
      { invalid = "${attr} is not a package"; }
    else if found && minimum != "" && (version == null || version == "") then
      { invalid = "${attr} has no version to compare"; }
    else
      {
        system = target;
        inherit found version;
        match = found && (minimum == "" || builtins.compareVersions version minimum >= 0);
      };
}
