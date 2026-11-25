# Filestash plugin limitations

This document records the limits of the Filestash plugin system. It also
records security notes and gaps in the docs. Read the
[plugin overview](filestash-plugins.md) for the architecture and the
[development guide](filestash-plugin-development.md) for build steps.

Facts in this document come from the official docs, the repository source at
commit [`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`][source-commit], and the
[hardening guide][hardening-guide]. Test a plugin against the commit you
deploy. Where a source makes a claim, this document attributes the claim to
that source.

## Compiled plugin limits

A compiled plugin is part of the server binary. This form has three costs:

- A change needs a new build and a new deployment.
- The binary contains only the plugins you select in `server/plugin/index.go`.
- A plugin can reach the full Go process. There is no sandbox.

The guide states the cost directly: "changing anything requires to recompile
the software."

The hardening guide covers the static build. It states that plugins are set at
compile time. It also states that the `/about` page lists them. The guide uses
that property to reduce the attack surface.

`plg_dlopen` is a special case. The guide states:

> "This approach is not beginner friendly and requires compiling and deploying
> the core binary and all plugins together as a single unit. It is expected to
> be deprecated once runtime plugins gain support for backend functionalities."

Do not start new work with `plg_dlopen`.

## Runtime plugin limits

The guide sets the current boundary:

> "As of today, their scope is limited to frontend customisation, but work is
> ongoing to extend them into the backend as well via RPC"

The guide lists these module types today: `css`, `favicon`, `xdg-open`,
`patch`, `authentication`, `authentication`, `authorisation`, `lifecycle`.
The duplicated `authentication` is on the page verbatim. The cookbook uses
`abi` for WASM modules instead. The code is the final reference.

Other runtime limits:

1. Keep the ZIP intact. Filestash reads modules from the archive.
2. The `entrypoint` value must match the archive entry name exactly.
3. An unknown module `type` stops discovery with `ErrNotImplemented`.
4. No config flag enables a single runtime plugin. Add or remove the ZIP.
5. Plugins load at startup. A new plugin needs a restart.
6. Check `/about` to see which plugins are active.

The [2025 recap][2025-recap] described runtime plugins as ZIP files for
frontend apps, themes, and patches. It marked backend WASM as 'coming soon'.
The current plugin-development page says in its introduction that runtime
plugins focus on frontend customisation. Its module list also includes the
backend Rust types. Treat the recap as a roadmap, not a guarantee.

## WASM limits

The Rust blog states the goal of "strict security boundaries with explicit
filesystem and network permissions." The boundaries are real but narrow.

### Network

- The allowlist uses exact `tcp://host:port` entries.
- DNS resolution uses the same allowlist.
- The adapter writes only IPv4 addresses.
- A connect call uses a 10 second timeout.
- A denied call returns errno 2.
- Hosts outside the allowlist are unreachable.

Rust standard library TCP does not work on `wasm32-wasip1` by default. The
network example needs `enable-network.patch`. That example needs nightly Rust
and `-Zbuild-std=std,panic_abort`. A stable toolchain is enough for the other
examples.

### Filesystem

- Only `file:///` permissions create mounts.
- The host path must exist at startup. A missing path stops discovery.
- The guest uses the unexpanded template string as its path.
- No mount means no access to that host path.

### Host functions

A module gets WASI preview 1 plus the listed `env` host functions. Requests,
responses, context, logs, auth, and routes use those functions. There are no
environment variables. There is no process launch function. There is no raw
socket API beyond the `sock_*` functions.

### Capabilities

A capability exists only when the module exports its `capability_*` marker.
Unimplemented authorisation methods deny by default. The cookbook authorisation
example implements `ls`, `cat`, and `stat`. It denies `mkdir`, `rm`, `mv`,
`save`, and `touch`.

HTTP route middleware names come from an allowlist. The list contains
`api_headers`, `index_headers`, `secure_headers`, `session_start`,
`session_try`, `logged_in_only`, `admin_only`, `body_parser`, `rate_limiter`,
`public_cors`, `secure_origin`. An unknown name stops route registration.

## Deprecated and legacy hooks

The guide marks three frontend hooks as historical:

| Hook | Status |
| --- | --- |
| `Hooks.Register.Static` | Backwards compatibility. Do not use. |
| `Hooks.Register.FrontendOverrides` | Predates the current frontend. |
| `Hooks.Register.XDGOpen` | Historical way to create apps. |

Use `patch` modules or `Hooks.Register.StaticPatch` for new frontend work. Use
`xdg-open` modules for new viewer apps.

## Compatibility gaps

No fetched docs page gives a plugin compatibility matrix. No page gives a
plugin API version rule. Record these facts before you upgrade Filestash:

- The baseline commit uses Go 1.27 toolchains in CI.
- The build uses the `fts5` Go tag.
- The hardening guide names Linux on amd64 or arm.
- The Rust SDK targets `wasm32-wasip1`.
- The cookbook WASM examples use edition 2021.

Test a plugin against the exact Filestash commit you deploy. The `/about` page
shows the commit hash of a running build.

## Security notes

The hardening guide covers a static build in isolation. It lists these
defaults:

- The client does not run untrusted third-party code or resources.
- JavaScript cannot read the authentication cookie.
- The client blocks loading in an iframe. Use
  `features.protection.iframe` to allow a domain.
- The client blocks cross-domain API calls unless an API key allows the
  origin.
- The client blocks MIME sniffing.
- The client blocks reflected cross-site scripting.
- HTTP GET calls cannot change server or storage state.
- CSRF protection is active.

Other guide notes:

- Set `general.force_ssl` to true to enable STS.
- Set `general.host` or `APPLICATION_URL` to enable origin checks.
- The auth endpoints are rate limited by default.
- `plg_admin_nil` can remove the admin console.
- `/about` shows the installed plugins, the commit hash, the binary hash, and
  the config hash.

The authorization guide states: "In all the use cases we've seen so far, this
interface has never been defeated." Treat that as a claim from the source. The
guide also warns that RBAC is overkill for simple cases and too blunt for some
complex cases.

Storage security depends on the connector. The hardening guide lists hardened
variants:

| Plugin | Change |
| --- | --- |
| `plg_backend_sftp_hardened` | Requires a host key |
| `plg_backend_webdav_hardened` | Allows HTTPS only |
| `plg_backend_s3_hardened` | Requires an encryption key |
| `plg_backend_git_hardened` | Allows git over SSH only |

The guide states that hardening happens "on a protocol-per-protocol basis".

## Operational caveats

- The search UI appears only when a search plugin is installed.
- Full text search over a large S3 bucket can cost bandwidth. The guide warns
  against it.
- `plg_image_golang` is a memory safe thumbnailer but the guide calls it much
  slower. `plg_image_light` is the legacy thumbnailer.
- `plg_config_s3` and `plg_config_env` are compiled plugins. They need a
  rebuild.
- `plg_config_env` makes the config read only.
- `plg_starter_http` expects a reverse proxy to terminate TLS.
- With `plg_starter_web`, Let's Encrypt challenges need HTTP traffic. A
  Cloudflare rule that blocks HTTP can break renewal. Use
  `plg_starter_http` or `plg_starter_httpsfs` in that case.
- `plg_starter_https` uses self-signed certificates. Users see a warning
  unless they install the root certificate.
- To identify the starter in a build, open `/about` and look for a name with
  `starter`.

## Documentation conflicts

Record these conflicts before you rely on a doc:

1. The guide introduction says runtime plugins focus on frontend customisation.
    The same page lists backend Rust module types, and the cookbook and Rust blog
    show backend WASM capability.
2. The guide lists duplicated `authentication` in the runtime module types.
    The code uses `abi` and detects capabilities from exports.
3. The guide calls the plugin folder `plugins/`. The code uses
    `data/state/plugins/` by default.
4. The plugin-development page gives no shell commands for compiled plugins.
    The commands in the [development guide](filestash-plugin-development.md)
    come from the repository `Makefile` and `Jenkinsfile`.
5. [The 2025 recap][2025-recap] marks WASM support as coming soon. The current
    source ships it.

When a doc and the source disagree, trust the source at the commit you deploy.

[source-commit]: https://github.com/mickael-kerjean/filestash/tree/283d75bad7b799ab6233a32a0d5d038c5d2ed3cd
[hardening-guide]: https://downloads.filestash.app/upload/hardening-guide.pdf
[2025-recap]: https://filestash.app/2026/01/02/filestash-2025-recap
