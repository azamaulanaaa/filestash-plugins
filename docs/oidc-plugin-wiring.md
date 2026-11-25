# Wire the OIDC package into Filestash

This document shows how a maintainer connects the `oidc` package to a
compiled Filestash plugin. The package holds the login logic. The plugin
holds the Filestash interface, the form, and the HTTP writes.

The package imports no Filestash code. Copy the `oidc/` folder into the
Filestash tree at `server/plugin/plg_authentication_oidc/oidc/`.
The import path then matches the Filestash module.
The blank import of the plugin package compiles the copied folder.
The build needs no module download.

## Wire the adapter

The adapter maps `middleware.identity_provider.params` into a `Config` value.
It then calls the flow. The flow builds the redirect and maps the claims.

```go
package plg_authentication_oidc

import (
    "context"
    "net/http"
    "time"

    . "github.com/mickael-kerjean/filestash/server/common"

    "github.com/mickael-kerjean/filestash/server/plugin/plg_authentication_oidc/oidc"
)

func init() {
    Hooks.Register.AuthenticationMiddleware("oidc", Plugin{})
}

type Plugin struct{}

func newAdapter(params map[string]string) (oidc.ExampleAdapter, error) {
    client := &http.Client{Timeout: 10 * time.Second}
    keys := &oidc.HTTPKeyStore{Client: client}
    adapter, err := oidc.NewExampleAdapter(params, client, keys)
    if err != nil {
        return oidc.ExampleAdapter{}, err
    }

    keys.Endpoint = adapter.Flow.Endpoints.JWKS
    return adapter, nil
}

func (Plugin) EntryPoint(
    idpParams map[string]string,
    req *http.Request,
    res http.ResponseWriter,
) error {
    adapter, err := newAdapter(idpParams)
    if err != nil {
        return oidc.ErrAuthenticationFailed
    }

    original := req.URL.Query().Get("state")
    address, err := adapter.EntryPoint(original)
    if err != nil {
        return oidc.ErrAuthenticationFailed
    }

    http.Redirect(res, req, address, http.StatusSeeOther)
    return nil
}

func (Plugin) Callback(
    formData map[string]string,
    idpParams map[string]string,
    res http.ResponseWriter,
) (map[string]string, error) {
    adapter, err := newAdapter(idpParams)
    if err != nil {
        return nil, oidc.ErrAuthenticationFailed
    }

    return adapter.Callback(context.Background(), formData["state"], formData["code"])
}
```

The plugin writes the redirect with status `303`. The flow keeps the keys of
the original state value. The flow adds one `oidc` key with an encrypted
payload. The callback reads that key and rejects a changed or old value.

## Build the plugin

1. Copy the `oidc/` folder to `server/plugin/plg_authentication_oidc/oidc/`.
2. Add the plugin package to `server/plugin/index.go` as a blank import.
3. Implement `Setup()` with the form keys in the table below.
4. Build the server with the `fts5` build tag.
5. Open `/about` and check that `oidc` appears in the plugin list.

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

The adapter returns only session attributes. It does not return tokens, the
client secret, or the state key. The package blocks those attribute names.
The plugin may map any `*oidc.Error` to `oidc.ErrAuthenticationFailed`.

Cache the adapter in `Onload` when the server starts. A cached adapter keeps
the discovery document and the JWKS keys in memory. Refetch the JWKS keys
once when the ID token names an unknown key ID.

Test the plugin against the exact Filestash commit that you deploy.
