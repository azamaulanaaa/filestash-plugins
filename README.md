# Filestash plugins

This repository is the distribution home for four
[Filestash](https://github.com/mickael-kerjean/filestash) plugins: OIDC, S3,
Share, and Share Modal. The source baseline is Filestash commit
[`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`][baseline]. Test each plugin
against the commit that you deploy. The `/about` page shows the commit of a
running server.

## Repository layout

| Path | Contents |
| --- | --- |
| `plugins/oidc/` | OIDC authentication plugin source |
| `plugins/s3/` | S3 storage plugin source |
| `plugins/share/` | Share backend plugin source |
| `plugins/share-modal/` | Runtime patch source and build script |
| `docs/` | Install, release, and background documents |
| `scripts/` | Checks, builds, and smolvm helpers |

OIDC, S3, and Share are compiled into the Filestash binary. Share Modal is a
runtime ZIP that the server reads at startup.

## Plugins

| Plugin | Artifact | Install path | Guide |
| --- | --- | --- | --- |
| OIDC | Source, compiled authentication | `server/plugin/plg_authentication_oidc/oidc/` | [OIDC guide](plugins/oidc/README.md) |
| S3 | Source, compiled storage, drop-in `s3` replacement | `server/plugin/plg_backend_s3_stream/` | [S3 guide](plugins/s3/README.md) |
| Share | Source, compiled share backend | `server/plugin/plg_share_proper/` | [Share guide](plugins/share/README.md) |
| Share Modal | ZIP, runtime patch | `$FILESTASH_PATH/state/plugins/` | [Modal guide](plugins/share-modal/README.md) |

Read the [install guide](docs/install.md) for the copy steps, the blank
imports, and the build command for each plugin.

## Deployment notes

- S3 replaces the upstream `plg_backend_s3` plugin. Remove the upstream import
  from `server/plugin/index.go` and add the `plg_backend_s3_stream` import.
- Use the same version of Share and Share Modal.
- OIDC, S3, and Share need a rebuilt Filestash binary.
- Share Modal needs a server restart. It needs no rebuild.

## CI

The checks run on pushes to `main` and `feature/**`:

- The `plugin-build` job compiles OIDC, S3, and Share against the baseline.
- The `runtime-plugin` job builds the Share Modal ZIP.
- `make ci` runs the general checks.
- `make check-plugins` compiles the compiled plugins.
- `make build-share-modal` builds the runtime ZIP.

## Release

Each plugin has its own tag: `oidc/v*`, `s3/v*`, `share/v*`, and
`share-modal/v*`. A compiled plugin publishes a source tarball. Share Modal
publishes a ZIP. Each release has a SHA-256 checksum file.

Release from `main`, not from a feature branch. Read the
[release guide](docs/release.md) for the asset names and the workflow steps.

## Publishing

Check the remote. If the checkout has no remote, add one:

```sh
git remote add origin https://github.com/<owner>/filestash-plugins.git
git push -u origin main
```

A tag starts a release. For example, to release S3 version 0.1.0:

```sh
git tag s3/v0.1.0
git push origin s3/v0.1.0
```

## Background

The documents below describe the Filestash plugin system:

- [Plugin overview](docs/filestash-plugins.md)
- [Plugin development](docs/filestash-plugin-development.md)
- [Runtime plugins](docs/filestash-plugin-runtime.md)
- [Plugin limitations](docs/filestash-plugin-limitations.md)
- [Share plugin design](docs/filestash-share-plugin-design.md)
- [OIDC design](docs/oidc-plugin-design.md)
- [OIDC decisions](docs/oidc-plugin-decisions.md)
- [OIDC wiring](docs/oidc-plugin-wiring.md)
- [Sandbox checks](docs/smolvm.md)

## License

The plugin source in this repository uses the MIT license. See
[LICENSE](LICENSE). A binary that contains a plugin and Filestash is subject
to the Filestash AGPLv3 license, because Filestash is AGPLv3.

[baseline]: https://github.com/mickael-kerjean/filestash/tree/283d75bad7b799ab6233a32a0d5d038c5d2ed3cd
