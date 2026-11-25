# Build a Filestash plugin

This document gives build steps for each Filestash plugin type. Read the
[plugin overview](filestash-plugins.md) first. It explains the architecture and
the core interfaces.

Use the [plugin limitations](filestash-plugin-limitations.md) document before
you commit to an approach. Use the
[runtime plugin reference](filestash-plugin-runtime.md) for the full WASM
module detail.

Source facts and examples come from the Filestash source at commit
[`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`][source-commit]. Test your plugin
against the commit you deploy.

## Choose the build path

| Goal | Path |
| --- | --- |
| Change a CSS theme or favicon | Runtime plugin with `css` or `favicon` |
| Change frontend JavaScript | Runtime plugin with `patch` |
| Add a viewer or editor | Runtime plugin with `xdg-open` |
| Add bounded backend logic | Runtime WASM plugin with `abi` |
| Implement a storage backend | Compiled plugin |
| Use a Go library directly | Compiled plugin |
| Configure an existing feature | No code. Use configuration. |

## Build a compiled plugin

Compiled plugins live in Go packages under `server/plugin/`. The binary
contains only the plugins you select.

### 1. Create the package

Copy a documented example. The guide names `plg_search_example` and
`plg_authorisation_example` as starting points. Use this scaffold:

```go
package plg_interface_example

import (
    . "github.com/mickael-kerjean/filestash/server/common"
)

func init() {
    Hooks.Register.XXX(Impl{})
}

type Impl struct{}

func (this Impl) ...
```

Replace `XXX` with the hook you need. Implement the matching interface from
[the overview](filestash-plugins.md#core-interfaces).

### 2. Register the plugin

Call the right registry inside `init()`.

Storage plugins use the backend driver registry:

```go
func init() {
    Backend.Register("local", &Local{os.Getenv("LOCAL_BACKEND_SECRET")})
}
```

Other plugins use `Hooks.Register`. Examples from the baseline commit:

```go
func init() {
    Hooks.Register.AuthenticationMiddleware("wordpress", Wordpress{})
}
```

```go
func init() {
    Hooks.Register.SearchEngine(ExampleSearch{})
}
```

```go
func init() {
    Hooks.Register.AuthorisationMiddleware(AuthM{})
}
```

```go
func init() {
    Hooks.Register.Thumbnailer("image/jpeg", thumbnailer{})
}
```

```go
func init() {
    Hooks.Register.Starter(Start)
}
```

Some registrations run inside `Onload`. This pattern is common when the plugin
needs config values first:

```go
func init() {
    Hooks.Register.Onload(func() {
        Hooks.Register.Thumbnailer("video/mp4", &ffmpegThumbnail{})
    })
}
```

### 3. Add a config option

Register config fields inside an `Onload` callback. The guide uses this
pattern:

```go
func init() {
    Hooks.Register.Onload(func() {
        PluginEnable()
    })
}

var PluginEnable = func() bool {
    return Config.Get("features.foobar.enable").Schema(
        func(f *FormElement) *FormElement {
            if f == nil {
                f = &FormElement{}
            }
            f.Name = "enable"
            f.Type = "enable"
            f.Target = []string{}
            f.Description = "Enable/Disable the foobar feature"
            f.Default = false
            return f
        },
    ).Bool()
}
```

To replace the config store, implement `LoadConfig` and `SaveConfig`:

```go
func LoadConfig() ([]byte, error) {
    // return the configuration as JSON
}

func SaveConfig(v []byte) error {
    // persist the JSON configuration
}
```

### 4. Add the blank import

Open `server/plugin/index.go`. Add a blank import for your package:

```go
_ "github.com/mickael-kerjean/filestash/server/plugin/plg_interface_example"
```

Go runs `init()` when it compiles that import. Without the import, the plugin
does not exist in the binary. Filestash embeds this file at build time through
`embed.go` and uses it to build the plugin list.

### 5. Compile

The repository `Makefile` uses these targets:

```sh
make init
make build
```

`make init` runs `go get ./...` and `go generate -x ./server/...`.
`make build` runs this command:

```sh
go build --tags "fts5" -o dist/filestash cmd/main.go
```

The CI build in `Jenkinsfile` sets `CGO_ENABLED=0` and adds release flags:

```sh
CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -ldflags="-s -w" --tags fts5 \
  -o dist/release/filestash_linux_amd64.bin cmd/main.go
```

Keep the `fts5` build tag when you build a release. The full text search
plugin needs it.

### 6. Verify

Start the server. Open `/about`. Confirm that your plugin appears in the list.

## Build a runtime plugin

A runtime plugin is one ZIP archive. Keep the archive intact. Do not unpack it
in the plugin directory.

### 1. Create the manifest

Add `manifest.json` at the root of the archive:

```json
{
    "author": "Example Author",
    "version": "v0.0",
    "modules": [
        { "type": "css", "entrypoint": "index.css" }
    ]
}
```

Each module needs a `type` and an `entrypoint`. The `entrypoint` value must
match the archive entry name exactly.

### 2. Add module files

Add each entrypoint file to the archive. Do not add a directory prefix unless
the manifest includes that prefix.

### 3. Pack the archive

Build the ZIP from the files. The cookbook uses this form:

```sh
zip -j example.zip manifest.json index.css
```

### 4. Install

The docs call the target the `plugins/` directory. The code uses
`data/state/plugins/` by default. Set `FILESTASH_PATH` to move the data root.

1. Copy `example.zip` into the plugin directory.
2. Restart Filestash.
3. Open `/about` and find your plugin.

Remove the ZIP and restart to disable the plugin.

## Frontend modules

### CSS and favicon

The `css` module injects a stylesheet. Themes use this module.

The `favicon` module replaces the favicon. Use a PNG, an SVG, or an ICO file.

### Patch modules

A `patch` module carries a git-style diff. Filestash applies the diff to the
frontend assets at runtime. The guide states the reach of this approach:

> "Because patches operate on the full frontend assets, the surface area is
> effectively 100% of the frontend code"

The frontend switched from React to vanilla JS in 2025. The project chose
patches instead of a large hook API.

To build a patch plugin:

1. Identify the asset to change. Examples at the baseline commit include
    `public/assets/pages/filespage/thing.js` and
    `public/assets/pages/viewerpage/application_editor.js`.
2. Produce a git-style diff for that asset.
3. Name the diff file, for example `index.diff`.
4. Add a `patch` module to the manifest with that entrypoint.
5. Pack the ZIP and install it.

`plg_override_actiondelete` and `plg_editor_codemirror` are compiled plugins
that call `Hooks.Register.StaticPatch`. They are not runtime ZIP `patch`
modules. The `plg_override_actiondelete` folder also carries a `manifest.json`,
so you can pack it as a runtime plugin. The guide describes a Glacier recall
button added through a patch.

### XDG-open modules

An `xdg-open` module registers a viewer for a MIME type:

```json
{
    "type": "xdg-open",
    "entrypoint": "/loader_swf.js",
    "mime": "application/x-shockwave-flash",
    "application": "skeleton"
}
```

The `application` key selects a shell:

| Shell | Use |
| --- | --- |
| `table` | Tabular formats |
| `map` | Geographic formats |
| `3d` | Three.js viewers |
| `image` | Image viewers |
| `skeleton` | A blank canvas |

With `skeleton`, export a default function and build the whole UI yourself.
With another shell, implement the shell interface. The `image` shell needs an
`IImage` implementation and gives you zoom and keyboard navigation.

## Build a Rust WASM plugin

The Rust SDK lives at `server/pkg/extension/sdk/rust`. The cookbook at
`server/plugin/plg_runtime_cookbook` holds one example per interface.

### 1. Create the crate

Use a `cdylib` for `wasm32-wasip1`:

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

### 2. Implement an interface

Implement the trait you need. Authorisation uses `Decision` values:

```rust
use filestash::*;

#[derive(Default)]
pub struct Plugin;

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

Unimplemented methods deny by default.

### 3. Expose capabilities

Use `register!` to export the capability:

```rust
register!(Page: Http);
register!(Plugin: Authentication);
register!(Plugin: OnInit + OnChanges + OnDestroy);
```

The SDK recognizes `Authorisation`, `Authentication`, `Http`, `OnInit`,
`OnChanges`, `OnDestroy`, and `Middleware`.

### 4. Compile

Run these commands:

```sh
rustup target add wasm32-wasip1
cargo build --release --target wasm32-wasip1
```

The output lands in `target/wasm32-wasip1/release/`.

### 5. Declare permissions

Add network hosts and directory mounts to the manifest. The cookbook uses:

```json
"permissions": [
    "tcp://demo.filestash.app:443",
    "file:///{{ .TMP_PATH }}"
]
```

Grant only what the module needs. A host without a declaration is unreachable.
A path without a mount is invisible.

### 6. Pack and install

Add an `abi` module for each WASM file:

```json
{ "type": "abi", "entrypoint": "authorisation.wasm" }
```

Pack the manifest and the WASM files into one ZIP. Copy the ZIP into the plugin
directory. Restart Filestash.

### Network build exception

Rust standard library TCP does not work on `wasm32-wasip1` by default. The
cookbook ships `enable-network.patch` for `permission_sock`. That example uses
nightly Rust:

```sh
rustup toolchain install nightly --component rust-src --target wasm32-wasip1
cargo +nightly build --release -Zbuild-std=std,panic_abort --target wasm32-wasip1
```

See the cookbook `Makefile` for the exact patch step.

## Use no-code options first

Many deployments need no plugin. Review these paths before you write code:

1. **Access rules.** Set allowed operations, chroot jails, allow lists, and
    read-only folders in configuration.
2. **RBAC.** Install `plg_middleware_rbac` from the settings pane.
3. **External policy.** Use `plg_authorisation_cerbos` or
    `plg_authorisation_iam`.
4. **Virtual filesystem.** Combine storages under one path tree with the VFS
    connector.
5. **Authentication templates.** Map IDP attributes to paths and roles with
    Go templates. Use `ENV_` values for secrets.
6. **Direct links.** Use signed URLs or JWT values for file links.
7. **Config storage.** Use `plg_config_env` or `plg_config_s3`.

## Development checklist

Before you ship a plugin:

1. Confirm that no existing plugin or config option meets the need.
2. Pick the smallest plugin family that works.
3. Keep the manifest entrypoints identical to the archive entry names.
4. Grant the minimum set of WASM permissions.
5. Implement every authorisation method that the deployment needs.
6. Keep the `fts5` tag in compiled release builds.
7. Add the blank import for every new compiled package.
8. Check `/about` after install.
9. Test a restart. Runtime plugins load at startup.
10. Read [plugin limitations](filestash-plugin-limitations.md) for the bounds.

[source-commit]: https://github.com/mickael-kerjean/filestash/tree/283d75bad7b799ab6233a32a0d5d038c5d2ed3cd
