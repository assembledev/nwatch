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
  found =
    if pkg == null then
      false
    else if !lib.isDerivation pkg then
      throw "${attr} is not a package"
    else
      builtins.seq pkg.drvPath true;
  version = if found && builtins.isString (pkg.version or null) then pkg.version else null;
in
{
  result = {
    system = target;
    inherit found version;
    match =
      if !found || minimum == "" then
        found
      else if version == null || version == "" then
        throw "${attr} has no version to compare"
      else
        builtins.compareVersions version minimum >= 0;
  };
}
