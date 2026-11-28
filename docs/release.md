# Release a plugin

This repository releases each plugin on its own. A release does not build the
other plugins. A release does not change a shared version file.

## Tag format

A tag names the plugin and the version:

```text
oidc/v0.1.0
s3/v0.1.0
share/v0.1.0
share-modal/v0.1.0
```

The plugin prefix is one of `oidc`, `s3`, `share`, or `share-modal`. The
version starts with `v` and uses three numbers: `vMAJOR.MINOR.PATCH`. A
suffix such as `-rc.1` is also valid.

The workflow validates the prefix and the version before it builds anything.
A tag with an unknown prefix or a bad version stops the run.

## Artifacts

| Plugin | Build step | Asset |
| --- | --- | --- |
| OIDC | `scripts/ci-plugins.sh` | `oidc-vX.Y.Z.tar.gz` |
| S3 | `scripts/ci-plugins.sh` | `s3-vX.Y.Z.tar.gz` |
| Share | `scripts/ci-plugins.sh` | `share-vX.Y.Z.tar.gz` |
| Share modal | `plugins/share-modal/build.sh` | `share-modal-vX.Y.Z.zip` |

Each asset has a checksum file with the same name and a `.sha256` suffix.

The source tarball uses `git archive`. It holds only the plugin directory.
The prefix is the asset name without the extension. For example, the OIDC
tarball unpacks to `oidc-v0.1.0/plugins/oidc/`.

The Share modal asset is the ZIP from `plugins/share-modal/build.sh`. The ZIP holds
`manifest.json` and `index.diff`. Do not unpack the ZIP in the plugin
directory.

Each checksum file holds the SHA-256 digest and the asset name. Check an
asset with this command:

```sh
sha256sum --check oidc-v0.1.0.tar.gz.sha256
```

## Checks before a release

The release workflow runs these steps for a compiled plugin:

1. It checks out the tag.
2. It installs Go and Python with `mise`.
3. It runs `scripts/ci-plugins.sh`.
4. It makes the source tarball with `git archive`.
5. It writes the SHA-256 checksum.
6. It creates the GitHub Release with generated notes.

The workflow runs these steps for the Share modal plugin:

1. It checks out the tag.
2. It installs Go and Python with `mise`.
3. It runs `plugins/share-modal/build.sh`.
4. It writes the SHA-256 checksum.
5. It creates the GitHub Release with generated notes.

The workflow needs the `contents: write` permission. It uses only the pinned
actions in the other workflows.

## Make a release

Run these commands from a clean `main` branch:

```sh
git tag oidc/v0.1.0
git push origin oidc/v0.1.0
```

The push starts the release workflow. The workflow does not push a commit and
does not make a merge commit. The tag points at the current `main` commit.

Use a new version for each release of one plugin. A tag that already exists
cannot be reused.

## Limits

- The workflow creates one release for one plugin tag.
- The workflow does not update `CHANGELOG.md`. The generated release notes
  come from the commits since the last tag.
- The workflow does not publish a container image.
- The workflow does not push to a package registry.
