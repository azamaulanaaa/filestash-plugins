# Runtime plugins

This document describes runtime plugins for Filestash. A runtime plugin is a
ZIP archive with a manifest and optional WebAssembly modules. You place the
archive in a directory. Filestash reads the archive at startup. You do not
rebuild the server.

This document records source facts. It does not assume future features. The
[plugin overview](filestash-plugins.md) explains when to use a runtime plugin.

## Scope today

The official guide states this limit:

> "As of today, their scope is limited to frontend customisation, but work is
> ongoing to extend them into the backend as well via RPC"

The guide also lists the supported module types today: `css`, `patch`,
`favicon`, `xdg-open`, `authentication`, `authorisation`, and `lifecycle`. The
page lists `authentication` two times. The shipped runtime cookbook adds
backend capability through WebAssembly modules of type `abi`. The Rust blog
post describes the same path. Both sources are current as of commit
[`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`][source-commit]. Test a plugin
against the commit you deploy.

Sources:

- [Plugin development guide](https://www.filestash.app/docs/guide/plugin-development.html)
- [Creating Filestash plugins in Rust](https://www.filestash.app/2026/09/10/rust-runtime-plugin/)
- [Runtime cookbook](https://github.com/mickael-kerjean/filestash/tree/master/server/plugin/plg_runtime_cookbook)

## Archive layout

A runtime plugin is one `.zip` file. Do not unpack it. Filestash reads module
files from inside the archive.

The manifest has four top-level keys. The Go struct in
`server/pkg/extension/index.go` defines them:

```go
type PluginImpl struct {
    Author      string              `json:"author"`
    Version     string              `json:"version"`
    Modules     []map[string]string `json:"modules"`
    Permissions []string            `json:"permissions"`
}
```

A frontend-only manifest from the guide:

```json
{
    "author": "Filestash Pty Ltd",
    "version": "v0.0",
    "modules": [
        { "type": "css", "entrypoint": "index.css" },
        { "type": "patch", "entrypoint": "index.diff" },
        { "type": "favicon", "entrypoint": "favicon.png" }
    ]
}
```

Each module has a `type` and an `entrypoint`. The `entrypoint` value must equal
the archive entry name exactly. A leading slash changes the name. Keep the
name in the manifest identical to the name in the archive.

Discovery code in `server/pkg/extension/discovery.go` does the following:

1. Read the plugin directory.
2. Skip subdirectories.
3. Skip files that do not end in `.zip`.
4. Open each `.zip` and find the entry named `manifest.json`.
5. Decode the manifest as JSON.
6. Load each declared module.

The guide warns about a common error:

> "Do not unzip anything inside the plugins/ directory. Keep the ZIP file in
> its original form as a .zip file, Filestash loads modules directly from the
> archive."

## Install and enable

The docs call the plugin directory `plugins/`. The code places it at
`data/state/plugins/` by default. Set `FILESTASH_PATH` to move the data root.
The plugin directory then becomes `$FILESTASH_PATH/state/plugins/`.

To install a runtime plugin:

1. Copy the `.zip` file into the plugin directory.
2. Restart Filestash.
3. Open `/about` to see the active plugins.

To remove a plugin, delete its `.zip` file and restart Filestash. No config flag
enables or disables a single runtime plugin. Presence of the archive is the
switch.

## Module types

| Type | Purpose | Typical entrypoint |
| --- | --- | --- |
| `css` | Inject CSS and change styling | `index.css` |
| `favicon` | Replace the favicon | `favicon.png` |
| `patch` | Change frontend JavaScript with a git-style diff | `index.diff` |
| `xdg-open` | Register a viewer or editor for a MIME type | `loader_swf.js` |
| `abi` | Load a WebAssembly module | `endpoint.wasm` |

The first four types are frontend types. The `abi` type loads a backend
WebAssembly module.

The guide describes `patch` as the general tool for JavaScript changes. The
patch applies to the full frontend asset set. Themes use a `css` entry.

An `xdg-open` module adds extra keys. Example from the guide:

```json
{
    "type": "xdg-open",
    "entrypoint": "/loader_swf.js",
    "mime": "application/x-shockwave-flash",
    "application": "skeleton"
}
```

The `application` key selects a shell. Known values include `table`, `map`,
`3d`, `image`, `skeleton`. The value `skeleton` gives a blank canvas. Your
loader must export a default function. Other shells define a typed interface,
such as `IImage`.

## WebAssembly modules

The cookbook uses `"type": "abi"` for every WASM module. Discovery code creates
a WASM instance for that type. The adapter then detects capabilities from
exported `capability_*` symbols.

A cookbook manifest:

```json
{
    "author": "Filestash Pty Ltd",
    "version": "v0.0",
    "modules": [
        { "type": "abi", "entrypoint": "endpoint.wasm" },
        { "type": "abi", "entrypoint": "oninit.wasm" },
        { "type": "abi", "entrypoint": "onchange.wasm" },
        { "type": "abi", "entrypoint": "onquit.wasm" },
        { "type": "abi", "entrypoint": "socket.wasm" },
        { "type": "abi", "entrypoint": "filesystem.wasm" },
        { "type": "abi", "entrypoint": "authentication.wasm" },
        { "type": "abi", "entrypoint": "authorisation.wasm" }
    ],
    "permissions": [
        "tcp://demo.filestash.app:443",
        "file:///{{ .TMP_PATH }}"
    ]
}
```

### Build chain

The SDK is a Rust crate named `filestash`. It lives at
`server/pkg/extension/sdk/rust`. A module is a `cdylib` built for
`wasm32-wasip1`.

Typical `Cargo.toml`:

```toml
[package]
name = "endpoint"
edition = "2021"

[lib]
path = "lib.rs"
crate-type = ["cdylib"]

[dependencies]
filestash = { path = "../../../pkg/extension/sdk/rust" }

[profile.release]
opt-level = "z"
lto = true
strip = true
```

Typical build step:

```sh
rustup target add wasm32-wasip1
cargo build --release --target wasm32-wasip1
```

The cookbook top-level `Makefile` builds each example. It then packs the WASM
files and the manifest into one ZIP. The ZIP goes to
`dist/data/state/plugins/`.

### Capabilities

Expose capabilities with the `register!` macro. The blog states the pattern:
implement an interface, expose it with `register!`, compile it, then reference
the WASM file in `manifest.json`.

```rust
register!(Page: Http);
register!(Plugin: Authorisation);
register!(Plugin: Authentication);
register!(Plugin: OnInit + OnChanges + OnDestroy);
```

The SDK recognizes these capabilities: `Authorisation`, `Authentication`,
`Http`, `OnInit`, `OnChanges`, `OnDestroy`, `Middleware`. Each capability adds
an exported marker and exported entrypoints. The adapter checks the marker
before it calls the module.

### Authorisation

Authorisation returns an allow or deny decision. Each operation has a method.
Unimplemented methods deny by default. The cookbook denies any path with a
segment named `top_secret`:

```rust
impl Authorisation for Plugin {
    fn ls(&self, _ctx: &impl Context, path: &str) -> Decision {
        self.check(path)
    }
    fn cat(&self, _ctx: &impl Context, path: &str) -> Decision {
        self.check(path)
    }
    fn stat(&self, _ctx: &impl Context, path: &str) -> Decision {
        self.check(path)
    }
}

impl Plugin {
    fn check(&self, path: &str) -> Decision {
        if path.split("/").any(|segment| segment == "top_secret") {
            log::warn!("[TOPSECRET] access denied");
            return Decision::Deny;
        }
        Decision::Allow
    }
}

register!(Plugin: Authorisation);
```

The cookbook implements `ls`, `cat`, `stat`. It does not implement `mkdir`,
`rm`, `mv`, `save`, `touch`. Those five operations deny by default.

### Authentication

`Authentication` has three parts: `setup`, `entrypoint`, `callback`. `setup`
returns form definitions. `entrypoint` writes a login form. `callback` reads
the submitted form and returns session data. The cookbook signs every user in
as `anonymous`.

### HTTP endpoints

`Http` adds routes. The cookbook adds `/api/example`:

```rust
impl Http for Page {
    fn routes(router: &mut Router<Self>) {
        router.get("/api/example", &["index_headers"], Page::index);
    }
}

register!(Page: Http);
```

Middleware names come from an allowlist in the Go adapter. The list contains
`api_headers`, `index_headers`, `secure_headers`, `session_start`,
`session_try`, `logged_in_only`, `admin_only`, `body_parser`, `rate_limiter`,
`public_cors`, `secure_origin`. An unknown name stops route registration.

### Lifecycle and middleware

`OnInit`, `OnChanges`, `OnDestroy` react to server events. `Middleware` inspects
a request and returns `Next::Continue` or `Next::Stop`.

### Host functions

The Rust SDK imports these functions from the host. They form the whole API
available inside a module:

- Request data: `req_method`, `req_path`, `req_header`, `req_url_query`
- Response data: `resp_status`, `resp_header`, `resp_write`
- Context data: `app_body`, `app_session`
- Logging: `log`
- Authentication:
  - `ffi_authentication_push_setup`
  - `ffi_authentication_pull_idp`
  - `ffi_authentication_pull_form`
  - `ffi_authentication_push_session`
  - `ffi_authentication_push_error`
- Authorisation:
  - `ffi_authorisation_pull_path`
  - `ffi_authorisation_pull_target`
  - `ffi_authorisation_push_allow`
- Middleware: `ffi_middleware_push_next`
- HTTP: `ffi_http_push_route`

`Context::body` and `Context::session` return JSON data. `log` maps levels:
1 = error, 2 = warning, 3 = info, any other value = debug. The Rust logger caps
output at info level.

## Permissions and security

The runtime uses `wazero` with WASI preview 1. Permissions in the manifest
grant network hosts and directory mounts. The blog states the goal:

> "enforce strict security boundaries with explicit filesystem and network
> permissions"

### Network permissions

A network permission uses this form:

```text
tcp://demo.filestash.app:443
```

The adapter keeps an exact `host:port` allowlist. `sock_connect` allows a
connection only when the `host:port` matches an entry. `sock_resolve` applies
the same rule to DNS lookups. Denied calls return errno 2. The adapter resolves
only IPv4 addresses. Connect calls use a 10 second timeout.

The standard Rust `wasm32-wasip1` target does not support TCP. The cookbook
ships `enable-network.patch`. The patch rewires Rust standard library calls to
the `sock_*` host functions. Its build uses nightly Rust and
`-Zbuild-std=std,panic_abort`.

### Filesystem permissions

A filesystem permission uses this form:

```text
file:///{{ .TMP_PATH }}
```

The adapter expands template keys such as `CONFIG_PATH`, `CERT_PATH`,
`PLUGIN_PATH`, `DB_PATH`, `FTS_PATH`, `LOG_PATH`, `TMP_PATH`. It checks that the
host path exists. It then mounts that host path in the guest. The guest path is
the unexpanded string. A module opens
`/{{ .TMP_PATH }}/example.log` for that example.

### Other boundaries

A module gets no environment variables. It gets no process launch function.
It gets no arbitrary host syscalls beyond WASI preview 1 and the listed host
functions. Stderr is forwarded to the server process.

## Cookbook examples

| Example | WASM file | Demonstrates |
| --- | --- | --- |
| `http/` | `endpoint.wasm` | A custom HTTP endpoint |
| `onInit/` | `oninit.wasm` | A server boot hook |
| `onChange/` | `onchange.wasm` | A config change hook |
| `onQuit/` | `onquit.wasm` | A shutdown hook |
| `permission_sock/` | `socket.wasm` | Network permission |
| `permission_fs/` | `filesystem.wasm` | Filesystem permission |
| `authorisation/` | `authorisation.wasm` | Path based allow and deny |
| `authentication/` | `authentication.wasm` | A login flow |

Each example has its own `Cargo.toml` and `Makefile`. The cookbook README calls
it "some example of runtime plugins for Filestash". Treat it as a starting
point, not a production base.

## Documentation gaps

Two details differ between sources. Record them before you build:

1. The guide lists `css`, `patch`, `favicon`, `xdg-open`, `authentication`,
    `authentication`, `authorisation`, and `lifecycle` as the supported module
    types. The cookbook uses `abi` for WASM modules.
2. The guide introduction says runtime plugins focus on frontend customisation.
    The same page lists backend Rust module types, and the cookbook and Rust blog
    show backend WASM capability.

The code is the final reference for both details. Read
`server/pkg/extension/discovery.go` and `server/pkg/extension/sdk/rust` before
you ship a plugin.

[source-commit]: https://github.com/mickael-kerjean/filestash/tree/283d75bad7b799ab6233a32a0d5d038c5d2ed3cd
