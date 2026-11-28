# OIDC plugin

This package adds an OpenID Connect login method to Filestash. The plugin
implements `IAuthentication` and registers the name `oidc`. It uses the
authorization code flow with PKCE and the RS256 algorithm. It uses the Go
standard library only.

## Install

1. Copy this directory into the Filestash plugin tree:

    ```sh
    cp -R plugins/oidc/. \
      <filestash-checkout>/server/plugin/plg_authentication_oidc/oidc/
    ```

2. Add this blank import to `server/plugin/index.go`:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_authentication_oidc/oidc"
    ```

3. Build the server with the `fts5` build tag:

    ```sh
    cd <filestash-checkout>
    go build --tags "fts5" -o dist/filestash cmd/main.go
    ```

4. Restart the server.
5. Select `oidc` in the admin authentication settings.
6. Fill the form with the provider values.

The glue file `plugins/oidc/filestash.go` uses the `fts5 || filestash` build
constraint. A build without the tag skips the glue and runs only the library
tests.

## Config

The admin stores the form values in `middleware.identity_provider.params`.
The core applies Go templates to each value before it calls the plugin. Use a
template such as `{{ .ENV_OIDC_CLIENT_SECRET }}` for the client secret.

| Key | Meaning |
| --- | --- |
| `issuer` | Provider issuer URL |
| `client_id` | Client ID |
| `client_secret` | Client secret |
| `redirect_uri` | Full callback URL |
| `scope` | Requested scope |
| `claim_user` | Source claim for `user` |
| `claim_id` | Source claim for `id` |
| `claim_email` | Source claim for `email` |
| `claim_role` | Source claim for `role` |
| `state_key` | Secret for state encryption |
| `endpoints` | Optional JSON endpoint overrides |
| `token_auth` | `basic` or `post` |
| `clock_skew` | Allowed time difference in seconds |
| `state_lifetime` | State age limit in seconds |

## Documents

- [OIDC design](../../docs/oidc-plugin-design.md)
- [OIDC decisions](../../docs/oidc-plugin-decisions.md)
- [OIDC wiring](../../docs/oidc-plugin-wiring.md)
- [Install guide](../../docs/install.md)
