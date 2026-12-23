# Releasing Versebay

The [Release artifacts workflow](.github/workflows/release.yml) in `chinnsenn/mygo-music` runs by manual dispatch. It packages the selected ref for macOS, Windows and Linux on arm64 and amd64 and stores the results as GitHub Actions artifacts. Creating and publishing a GitHub release are separate maintainer actions.

## Prepare a draft

1. Add the release notes to [CHANGELOG.md](CHANGELOG.md) and set the version in [mygo.config.ts](mygo.config.ts). Use a version with an unused tag in `chinnsenn/mygo-music`. The fork contains historical MyGo Music tags.
2. Run `go test ./internal/...`. Dispatch **Release artifacts** from the Actions tab for the exact ref you intend to release.
3. Download the six artifacts and check their packages. The build uses ad hoc signing on macOS and skips notarization. The workflow uses read-only repository access and requires no signing or updater credentials.
4. When ready, create a draft in the [fork's releases](https://github.com/chinnsenn/mygo-music/releases) for the tested commit. Use the tag `v<version>` and the matching changelog section. Attach the packages from the workflow and review the draft before publishing it by hand. Versebay releases are installed manually.

## Package locations

Bun evaluates the MyGo configuration. For a local build, run `go tool mygo build -platform <os>/<arch>` on the matching operating system. The workflow keeps the same layout under `build/`.

- `build/darwin-<arch>/` contains `Versebay.app` and `versebay-<version>-<arch>.dmg`. The disk image is the downloadable package.
- `build/windows-<arch>/` contains `Versebay.exe` and the installer `versebay-setup-<version>-<arch>.exe`. The installer includes the app's resources.
- `build/linux-<arch>/` contains the Debian and RPM packages, the `versebay-<version>-linux-<arch>.tar.gz` archive and `install.sh`. It also contains the `PKGBUILD` and any icon files it uses. Keep `install.sh` with the corresponding archive and run `sh install.sh` for a per-user install. Keep each architecture's files together if distributing the installer script or `PKGBUILD`.

## Podcast caption libraries

Versebay downloads the caption libraries from the upstream MyGo Music `sherpa-onnx-2.0.1` prerelease. Those assets are separate from Versebay release builds. See [Podcast captions](README.md#podcast-captions).
