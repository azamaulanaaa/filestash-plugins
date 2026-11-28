# Wire the OIDC package into Filestash

The `oidc` package holds the login logic and the Filestash plugin glue.
The glue lives in `plugins/oidc/filestash.go` behind the `fts5 || filestash`
build tag. The other files use the Go standard library only.
Copy the `plugins/oidc/` folder into the Filestash tree at
`server/plugin/plg_authentication_oidc/oidc/`.
The import path then matches the Filestash module.
The blank import of the plugin package compiles the copied folder.
The build needs no module download.

## Included glue

The plugin registers itself in `init()`:

- `common.Hooks.Register.AuthenticationMiddleware("oidc", Plugin{})` adds
  the `oidc` entry to the admin list.
- `common.Hooks.Register.OnConfig(clearFlowCache)` clears the flow cache
  when the config changes.

`Setup()` returns the admin form. The form element names are the
`idpParams` keys in the table below.
`EntryPoint()` reads the original `state` from the request query and sends
a `303` redirect to the provider.
`Callback()` reads `state` and `code` from the form data and returns the
session attributes.
On error, both methods log a safe debug message and return
`common.ErrAuthenticationFailed`.

The glue caches one `*Flow` per config map on first use.
It keys the cache with the JSON form of the params and clears the cache on
a config change.
One package-level `*http.Client` with a 10 second timeout serves discovery
and JWKS requests.
The library keeps the state, token, and claim checks.

## Build tag

The `filestash.go` file uses the `fts5 || filestash` build tag.
This repository's `go build`, `go vet`, and `go test` checks do not set the
tag, so they skip the glue.
The Filestash build sets `fts5` and compiles the glue.

## Build the plugin

1. Copy the `plugins/oidc/` folder to `server/plugin/plg_authentication_oidc/oidc/`.
2. Add this blank import to `server/plugin/index.go`:

    ```go
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_authentication_oidc/oidc"
    ```

3. Build the server with the `fts5` build tag.
4. Restart the server.
5. Select `oidc` in the admin authentication settings.
6. Fill the form with the provider values.

The admin stores the form values in `middleware.identity_provider.params`.
The core applies Go templates to those values before it calls the plugin.
Use a template such as `{{ .ENV_OIDC_CLIENT_SECRET }}` for the client secret.

## Config keys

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

The `endpoints` value uses the keys `authorization`, `token`, `jwks`, and
`userinfo`. All provider URLs must use HTTPS.

## Boundaries

The plugin returns only session attributes. It does not return tokens, the
client secret, or the state key. The package blocks those attribute names.

The plugin caches one flow per config on first use. It clears the cache when
the config changes. A cached flow keeps the discovery result in memory. The
flow refetches the JWKS keys once when the ID token names an unknown key ID.

Test the plugin against the exact Filestash commit that you deploy.
