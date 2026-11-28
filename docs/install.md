# Install the plugins

This guide gives the install steps for the four plugins. The steps assume a
Filestash source checkout at commit
[`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`][baseline]. The `/about` page of
a running server shows the commit of the deployed build.

## Requirements

- A Filestash source checkout at the baseline commit.
- Go 1.27.
- The `fts5` build tag for the compiled plugins.
- Python 3 for the Share modal build script.

## OIDC

The OIDC plugin is a compiled authentication plugin. Filestash reads the
package from `server/plugin/plg_authentication_oidc/oidc/`.

1. Copy the package:

    ```sh
    cp -R plugins/oidc/. \
      <filestash-checkout>/server/plugin/plg_authentication_oidc/oidc/
    ```

2. Add the blank import to `server/plugin/index.go`:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_authentication_oidc/oidc"
    ```

3. Build the server:

    ```sh
    cd <filestash-checkout>
    go build --tags "fts5" -o dist/filestash cmd/main.go
    ```

4. Restart the server.
5. Select `oidc` in the admin authentication settings.
6. Fill the form with the provider values.

Read the [OIDC plugin guide](../plugins/oidc/README.md) for the config keys and the
[wiring guide](oidc-plugin-wiring.md) for the full form contract.

## S3

The S3 plugin is a compiled storage plugin. It registers the backend type
`s3` and replaces the upstream `plg_backend_s3` plugin. Filestash reads the
package from `server/plugin/plg_backend_s3_stream/`.

1. Copy the package:

    ```sh
    cp -R plugins/s3/. \
      <filestash-checkout>/server/plugin/plg_backend_s3_stream/
    ```

2. Remove the upstream S3 blank import from `server/plugin/index.go`:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_backend_s3"
    ```

3. Add the blank import for this plugin:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_backend_s3_stream"
    ```

4. Build the server:

    ```sh
    cd <filestash-checkout>
    go build --tags "fts5" -o dist/filestash cmd/main.go
    ```

5. Restart the server.

Existing S3 connections keep their type, fields, and credentials. Read the
[S3 plugin guide](../plugins/s3/README.md) for the form fields and the range read
behavior.

## Share

The Share plugin is a compiled plugin. It replaces the core share routes.
Filestash reads the package from `server/plugin/plg_share_proper/`.

1. Copy the package:

    ```sh
    cp -R plugins/share/. \
      <filestash-checkout>/server/plugin/plg_share_proper/
    ```

2. Add the blank import to `server/plugin/index.go`:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_share_proper"
    ```

3. Build the server:

    ```sh
    cd <filestash-checkout>
    go build --tags "fts5" -o dist/filestash cmd/main.go
    ```

4. Restart the server.
5. Deploy the Share modal plugin for the matching frontend.

Read the [Share plugin guide](../plugins/share/README.md) for the route table and the
access rules.

## Share modal

The Share modal plugin is a runtime plugin. It is one ZIP archive with one
`patch` module. It does not change the server binary.

1. Build the ZIP:

    ```sh
    plugins/share-modal/build.sh
    ```

2. Copy the ZIP into the runtime plugin directory:

    ```sh
    cp plugins/share-modal/share-modal.zip \
      <filestash-data>/state/plugins/
    ```

    Without `FILESTASH_PATH`, the plugin directory is
    `data/state/plugins/` under the server working directory.

3. Restart the server.
4. Open `/about` and find the plugin.

Do not unpack the ZIP. Remove the ZIP and restart the server to disable the
plugin. Read the [Share modal guide](../plugins/share-modal/README.md) for the patch
contract and the request fields.

## Build checks

The repository checks the three compiled plugins against the baseline with
one command:

```sh
scripts/ci-plugins.sh
```

The command downloads the Filestash source into a temporary cache directory,
copies each package into the Filestash tree, runs `go generate` in
`server/pkg/env`, and runs `go build -tags fts5` and `go vet -tags fts5` for
each plugin package.

The Share modal build script downloads the baseline, checks the patch, and
packs the ZIP. The build stops when a check fails.

[baseline]: https://github.com/mickael-kerjean/filestash/tree/283d75bad7b799ab6233a32a0d5d038c5d2ed3cd
