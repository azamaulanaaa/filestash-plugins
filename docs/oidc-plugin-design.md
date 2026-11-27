# OIDC plugin design

This document proposes an OpenID Connect login plugin for Filestash.
It describes the interface, the identity mapping, the flows, and the limits.
A human must decide the open questions before implementation starts.

## Goal and scope

The plugin authenticates a user through an OpenID Connect provider.
It returns identity attributes to the Filestash core.
The core then creates the session and the storage connection.
The plugin does not grant file access.
Authorisation stays a separate concern.
This document covers the first open implementation of the plugin.

The upstream project documents an enterprise OIDC plugin.
Its source does not appear in the open plugin list.
This design targets an open implementation with the same login behaviour.

## Plugin interface and registration

### Choose the authentication interface

The plugin implements `IAuthentication` from `server/pkg/core/authentication.go`.
This interface answers the question "who is the user?".
It has three methods:

- `Setup()` returns a `Form` with the admin configuration fields.
- `EntryPoint()` writes the redirect to the provider authorization endpoint.
- `Callback()` exchanges the code and returns identity attributes.

The plugin registers itself in `init()`:

```go
func init() {
    Hooks.Register.AuthenticationMiddleware("oidc", Plugin{})
}
```

The admin selects `oidc` through `middleware.identity_provider.type`.
The admin UI saves the form values in `middleware.identity_provider.params`.
The core passes those values to both methods as `idpParams`.
The core also applies Go templates to `idpParams` before it calls the plugin.
This lets an admin reference secrets through values such as
`{{ .ENV_OIDC_CLIENT_SECRET }}`.

### Why not the other options

A storage plugin implements `IBackend` and answers "where are the files?".
An authorisation plugin implements `IAuthorisation` and answers
"what may the user do?".
Neither interface creates the login session.
Configuration templates cannot exchange an authorization code for tokens.

A compiled plugin can call the token endpoint and check ID token signatures.
A runtime WASM plugin cannot do this work with the current limits.
The runtime network allowlist uses exact `tcp://host:port` entries.
DNS checks use the same allowlist and return IPv4 addresses only.
Each connection has a 10 second timeout.
The guest gets no environment variables and cannot start a process.
TCP on `wasm32-wasip1` needs a nightly build and a patch.
The WASM `Authentication` callback also receives no request object.
Those limits make the compiled form the right choice for the first version.

## Identity mapping

The `Callback()` method returns a `map[string]string` of attributes.
The core passes those attributes through the attribute mapping templates.
The templates create the session data and the storage connection details.
Filestash does not create a separate user record for this plugin.
The core writes the encrypted session cookie after it opens the backend.

The plugin returns raw claims under their original names.
This matches the documented behaviour of the enterprise plugin.
That behaviour exposes claims such as `sub` to templates.
The plugin also adds these canonical keys:

- `user`: from `preferred_username`, then `email`, then `sub`.
- `id`: from `sub`.
- `email`: from `email` when the claim exists.
- `role`: from the configured groups claim, joined with commas.

The admin can change each source claim through the claim mapping configuration.
The plugin never returns tokens, the client secret, or the state key.
The core logs attributes at `DEBUG` level in the existing plugins.
Token fields in the attribute map would reach those logs.
The plugin must not return a `state` attribute.
The core uses that key for the login state.

## Configuration inputs

The admin configures the plugin through the `Setup()` form.
The values land in `middleware.identity_provider.params`.
The core templates each value before it calls the plugin.

| Input | Key | Purpose |
| --- | --- | --- |
| Issuer | `issuer` | Build and check the discovery URL |
| Client ID | `client_id` | Identify this client to the provider |
| Client secret | `client_secret` | Authenticate at the token endpoint |
| Redirect URI | `redirect_uri` | Receive the authorization code |
| Scope | `scope` | Request claims from the provider |
| User claim | `claim_user` | Select the source of `user` |
| ID claim | `claim_id` | Select the source of `id` |
| Email claim | `claim_email` | Select the source of `email` |
| Role claim | `claim_role` | Select the source of `role` |
| State key | `state_key` | Encrypt and sign the login state |
| Endpoints | `endpoints` | Override discovered URLs when needed |
| Token auth | `token_auth` | Select basic or post client authentication |
| Clock skew | `clock_skew` | Allow a small time difference in seconds |

The `endpoints` value uses the keys `authorization`, `token`, `jwks`, and
`userinfo`.

The redirect URI path must equal `/api/session/auth/`.
The host must match `general.host` or `APPLICATION_URL`.
The admin must register the full URI with the provider.
Set `general.force_ssl` to true when the deployment uses TLS.
The provider must use TLS in any deployment that handles real user data.

## Login and callback flow

The plugin uses the authorization code flow with PKCE.
It keeps all transient values inside the state value.
The missing request object in `Callback()` requires this choice.

1. The user opens `/api/session/auth/?action=redirect` with `label` and `state`.
2. The core sets the `ssoref` cookie and calls `EntryPoint()`.
3. `EntryPoint()` reads the original `state` from the request query.
4. It decodes the base64 JSON state and keeps all existing keys.
5. It creates a code verifier, a nonce, and a creation time.
6. It encrypts those values into one `oidc` state key with AES-GCM.
7. It encodes the state again with standard base64.
8. It sends a `303` redirect to the authorization endpoint.
9. The provider authenticates the user and redirects to the configured URI.
10. The core reads `code` and `state` from the query and calls `Callback()`.
11. `Callback()` decrypts the `oidc` key and checks the creation time.
12. It sends the code, the verifier, and the client credentials to the token endpoint.
13. It checks the ID token signature against the provider JWKS.
14. It checks `iss`, `aud`, `exp`, and `nonce` in the ID token.
15. It calls the userinfo endpoint when required claims are missing.
16. It maps the claims and returns the attributes to the core.
17. The core applies attribute mapping templates and opens the storage backend.
18. The core writes the encrypted session cookie and redirects the user.

The core sets `ssoref` to `label::state` with a 600 second lifetime.
The plugin must not change keys that `features.protection.signature` lists.
The state must keep its base64 JSON form for the core checks.
The code verifier must contain 43 to 128 valid characters.
The code challenge must use the S256 method.
The ID token nonce must equal the nonce from the encrypted state.
The plugin checks the ID token issuer against the configured issuer.
The plugin checks that the audience contains the client ID.
The plugin caches discovery data and JWKS keys on first use, cleared on
config change.
It refreshes JWKS keys once when it meets an unknown `kid`.

On error, the plugin returns `ErrAuthenticationFailed` for a user retry.
For other errors, the core redirects to the home page with an error.
The plugin does not write token values into error text or log lines.

## Logout

The core logout handler clears the Filestash session cookie.
It also closes the storage backend connection.
It does not call the provider end-session endpoint.
The provider session stays active after a Filestash logout.
The first version accepts that behaviour.
Logout at the provider needs a separate decision before implementation.

A later version could call `end_session_endpoint` after local logout.
That work needs `id_token_hint`, a post-logout URI, and a frontend change.
The first version does not keep the ID token for that purpose.

## Trust boundaries and runtime constraints

| Boundary | Input | Required check |
| --- | --- | --- |
| Browser | `state`, `code`, `error` | Check state integrity and age |
| Provider | Discovery, ID token, userinfo | Check TLS, issuer, and signature |
| Server process | Plugin Go code | Review code before deployment |
| Storage | Session attribute map | Let the core open the backend |
| Configuration | Client secret and state key | Keep both out of attributes |

The compiled plugin has full access to the server process.
The runtime has no sandbox for compiled code.
A security review must cover every dependency of the plugin.
The plugin uses the server network path to reach the provider.
Airgapped deployments cannot reach discovery or JWKS endpoints.

The compiled form needs a rebuild and a restart for each change.
There is no config flag that enables one compiled plugin.
The core selects one authentication plugin by type.
Multiple providers need a merge plugin or a separate design.
The build must keep the `fts5` tag.
The `/about` page shows the installed plugins and the commit hash.
Test the plugin against the exact Filestash commit you deploy.

The runtime WASM alternative has a smaller trust boundary.
It also has tighter limits than this flow needs.
It gets no environment variables and no raw headers in `Callback()`.
It cannot add a Go OIDC dependency to the server binary.
Those limits keep it out of scope for the first version.

## Verification plan

Build the server with the blank import for the new package.
Open `/about` and check that the plugin appears.
Log in with a valid account and check the returned attributes at `DEBUG` level.
Check that the storage path and role follow the attribute mapping rules.
Log in twice and check that a reused code fails.
Change the state value and check that login fails.
Log out and check that the Filestash session ends.
Restart the server and check that login still works.

## Open questions

1. Do you accept a compiled plugin and its rebuild requirement?
2. Should the registration name be `oidc` or the enterprise plugin name?
3. Should the first version support refresh tokens or the hybrid flow?
4. Which claim supplies `user`, and which claim supplies `role`?
5. Should the plugin return all raw claims or only mapped attributes?
6. Should static endpoints support airgapped deployments?
7. Which Go library checks the tokens, and may it become a dependency?
8. Where should the state key come from, and how should it rotate?
9. Should the plugin trigger logout at the provider?
10. Should one deployment support several providers through a merge plugin?
11. Which session lifetime and clock skew values do you accept?
12. Which Filestash commit is the implementation target?

## Sources

The four plugin documents in this repository are the source of truth.
They cover the interface, the build steps, the runtime, and the limits.
The following upstream sources supply the callback and logout details:

- [Authentication interface][core-auth]
- [Session authentication middleware][session-auth]
- [Session logout handler][session-logout]
- [Runtime authentication cookbook][cookbook-auth]
- [Guide to authentication][auth-guide]
- [OIDC setup page][oidc-setup]

[core-auth]: https://github.com/mickael-kerjean/filestash/blob/master/server/pkg/core/authentication.go
[session-auth]: https://github.com/mickael-kerjean/filestash/blob/master/server/pkg/session/handler_auth_idp.go
[session-logout]: https://github.com/mickael-kerjean/filestash/blob/master/server/pkg/session/handler_logout.go
[cookbook-auth]: https://github.com/mickael-kerjean/filestash/blob/master/server/plugin/plg_runtime_cookbook/authentication/lib.rs
[auth-guide]: https://www.filestash.app/docs/guide/authentication.html
[oidc-setup]: https://www.filestash.app/setup-oidc.html
