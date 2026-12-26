{
  lib,
  buildGoModule,
  makeWrapper,
  nix,
  libnotify,
}:

buildGoModule {
  pname = "nwatch";
  version = "0.3.0";
  src = ../.;
  vendorHash = null;

  checkFlags = [ "-short" ];

  nativeBuildInputs = [ makeWrapper ];
  postInstall = ''
    wrapProgram "$out/bin/nwatch" --prefix PATH : ${nix}/bin:${libnotify}/bin

    install -Dm644 systemd/nwatch.{service,timer} -t "$out/lib/systemd/user"
    substituteInPlace "$out/lib/systemd/user/nwatch.service" \
      --replace-fail "ExecStart=nwatch" "ExecStart=$out/bin/nwatch"
  '';

  meta = {
    description = "Get notified when a package, version, pull request or commit reaches a nixpkgs branch";
    homepage = "https://github.com/assembledev/nwatch";
    license = lib.licenses.mit;
    mainProgram = "nwatch";
    platforms = lib.platforms.linux;
  };
}
