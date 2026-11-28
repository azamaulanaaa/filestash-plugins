# Share plugin

This package adds link sharing as a compiled Filestash plugin.
It replaces the core share routes at the same paths.
The plugin registers routes before the core server builds its routes.
gorilla/mux uses the first route that matches a request.
The plugin handlers therefore run first.

## Access rules

Anyone with the `/s/{share}` URL can open the link.
The URL is the secret.
Each new link gets an id from crypto/rand.
The id has 128 bits of entropy and 22 base64url characters.
The plugin rejects a short slug or a custom slug on create.
An update keeps the stored id.
Older links keep their short ids.
The create response returns the generated id.
The plugin has no password step, no email proof, and no code proof.
It does not need SMTP.
A request to `/api/share/{share}/proof` gets HTTP 404.
The plugin does not call the core proof handler.

An empty expiry means that the link has no end date.
An expired link returns HTTP 410.

A link has one of two modes:

- `view` gives read access only.
- `edit` on a file allows a content change through POST `/api/files/cat`.
  Delete, rename, and WebDAV writes stay blocked.
- `edit` on a directory allows adding, deleting, and changing files.

The plugin stores each mode with the core flags.
`view` sets `can_read` and clears `can_write` and `can_upload`.
`edit` on a file sets `can_read` and `can_write` and clears `can_upload`.
`edit` on a directory sets all three flags.

The plugin writes a mode marker named `plg_share_mode` in the share params JSON.
A link without that marker gets view mode.
The plugin ignores password and users values on older links.
Their expiry value still applies.
Older short ids keep working. The plugin does not rewrite them.

The plugin keeps the existing share modal.
The frontend patch is in `plugins/share-modal/`.

## Paths

| Path | Method | Purpose |
| --- | --- | --- |
| `/api/share` | GET | List the links of a path |
| `/api/share/{share}` | PUT | Create or update a link |
| `/api/share/{share}` | DELETE | Delete a link |
| `/api/share/{share}/proof` | POST | Return HTTP 404 |
| `/s/{share}` | GET | Serve the share page |
| `/s/{share}` prefix | any | Serve files through WebDAV |

The plugin keeps the core middleware chains.
The chains supply the headers, origin checks, rate limits,
body parsing, session start, and share ownership checks.

## Install and build

1. Copy this directory into your Filestash checkout:

    ```sh
    cp -R plugins/share/. \
      <filestash-checkout>/server/plugin/plg_share_proper/
    ```

2. Add this blank import to `server/plugin/index.go`:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_share_proper"
    ```

3. Build the server with the `fts5` tag:

    ```sh
    cd <filestash-checkout>
    go build --tags "fts5" -o dist/filestash cmd/main.go
    ```

4. Restart the server.
5. Open `/about`. Check that the plugin appears in the list.

The glue files use the build constraint `fts5 || filestash`.
The `fts5` build includes them.
This repository does not set `fts5` for its own Go checks.
The checks therefore use the policy files only.

## Policy files

`policy.go` has no Filestash imports.
`policy_test.go` checks the modes, the expiry, the older links,
and the HTTP status of the proof route.
Run the checks from this directory:

```sh
gofmt -l plugins/share
go vet ./...
go test ./...
```
