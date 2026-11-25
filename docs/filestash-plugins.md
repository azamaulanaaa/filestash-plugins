# Filestash plugins

This document describes the plugin system of
[Filestash](https://github.com/mickael-kerjean/filestash). It serves as the
entry point for the plugin documents in this directory.

Filestash keeps its core small. It moves product decisions into plugins. The
project states the rule this way:

> "anything that's not a fundamental truth of the universe lives in a plugin"

A plugin can add a storage connector, change authentication, add a viewer, or
replace the look of the client. You can also configure many features without
code.

## The two plugin families

| Family | Form | Change method | Surface |
| --- | --- | --- | --- |
| Compiled | Go package in binary | Edit `index.go` and compile | Full core |
| Runtime | ZIP with a manifest | Copy ZIP and restart | Frontend, WASM |

The compiled form reaches the whole core. The runtime form reaches the
frontend and a bounded set of backend interfaces. A runtime archive needs a
file named `manifest.json`.

The official guide describes the trade-off:

> "Compiled Plugins: built directly into the server binary. These have existed
> since the early days of Filestash and have access to the entire surface area
> for customisation. Those are the most powerfull but changing anything
> requires to recompile the software."
>
> "Runtime Plugins : easier to use since they do not need to be compiled into
> the software. These are ZIP files placed in the plugins/ directory. As of
> today, their scope is limited to frontend customisation, but work is ongoing
> to extend them into the backend as well via RPC"

The runtime path now also carries WebAssembly modules. See
[runtime plugins](filestash-plugin-runtime.md) for the current module list.

## Core interfaces

The core interfaces live in `server/pkg/core/`. A compiled plugin implements
one or more of them. The definitions below come from the `master` branch at
commit [`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`][source-commit]. Test your
plugin against the commit you deploy. The `/about` page shows that commit.

### Storage

`server/pkg/core/storage.go`:

```go
type IBackend interface {
    Init(params map[string]string, app *App) (IBackend, error)
    Ls(path string) ([]os.FileInfo, error)
    Stat(path string) (os.FileInfo, error)
    Cat(path string) (io.ReadCloser, error)
    Mkdir(path string) error
    Rm(path string) error
    Mv(from string, to string) error
    Save(path string, file io.Reader) error
    Touch(path string) error
    LoginForm() Form
}
```

### Authentication and authorisation

`server/pkg/core/authentication.go`:

```go
type IAuthentication interface {
    Setup() Form
    EntryPoint(
        idpParams map[string]string,
        req *http.Request,
        res http.ResponseWriter,
    ) error
    Callback(
        formData map[string]string,
        idpParams map[string]string,
        res http.ResponseWriter,
    ) (map[string]string, error)
}
```

`server/pkg/core/authorisation.go`:

```go
type IAuthorisation interface {
    Ls(ctx *App, path string) error
    Cat(ctx *App, path string) error
    Stat(ctx *App, path string) error
    Mkdir(ctx *App, path string) error
    Rm(ctx *App, path string) error
    Mv(ctx *App, from string, to string) error
    Save(ctx *App, path string) error
    Touch(ctx *App, path string) error
}
```

Authentication answers "who is the user?" Authorisation answers "what may the
user do?" The [authorization guide][auth-guide] defines the model as
`f(identity, resource) -> grant | deny`.

[auth-guide]: https://www.filestash.app/docs/guide/authorization.html

### Search, files, and thumbnails

`server/pkg/core/search.go`:

```go
type ISearch interface {
    Query(ctx App, basePath string, term string) ([]IFile, error)
}
```

`server/pkg/core/file.go`:

```go
type IFile interface {
    os.FileInfo
    Path() string
}

type IThumbnailer interface {
    Generate(
        io.ReadCloser,
        *App,
        *http.ResponseWriter,
        *http.Request,
    ) (io.ReadCloser, error)
}
```

### Other core interfaces

| Interface | File | Purpose |
| --- | --- | --- |
| `IAuditPlugin` | `audit.go` | Query audit trails |
| `IDirectoryService` | `directory.go` | Search a user directory |
| `ILogger` | `logger.go` | Write log messages |
| `IMetadata` | `metadata.go` | Get, set, and search metadata |
| `ITracer`, `ISpan` | `tracer.go` | Add trace spans |
| `ITrigger`, `IAction` | `workflow.go` | Build workflow steps |
| `ITriggerEvent` | `workflow.go` | Carry an event value |

HTTP middleware uses function types from `server/pkg/core/http.go`:

```go
type HandlerFunc func(*App, http.ResponseWriter, *http.Request)

type Middleware func(HandlerFunc) HandlerFunc
```

The `App` type carries the backend, the request body, the session, the share,
and the context. See `server/pkg/core/app.go`.

`server/common/index.go` aliases the core types into the plugin namespace.
Plugins import `github.com/mickael-kerjean/filestash/server/common` and use the
short names.

## Registries and hooks

Plugins register themselves in Go `init()` functions. Two registries receive
them.

The backend driver registry lives in `server/pkg/kernel/backend.go`:

```go
func (d *Driver) Register(name string, driver IBackend)
```

A storage plugin calls `Backend.Register("local", ...)`. The name becomes the
`type` key in storage configuration.

The hook registry lives in `server/pkg/kernel/plugin.go`. Plugins call
`Hooks.Register.X(...)`. The main hooks follow:

| Hook | Purpose |
| --- | --- |
| `HttpEndpoint` | Add an API route or a page |
| `AuthenticationMiddleware` | Add a named login method |
| `AuthorisationMiddleware` | Decide which operations a user may run |
| `SearchEngine` | Replace search |
| `Thumbnailer` | Generate thumbnails for a MIME type |
| `Middleware` | Wrap HTTP handlers |
| `CSS` | Add static CSS |
| `StaticPatch` | Patch frontend files |
| `Favicon` | Replace the favicon |
| `Onload` | Run code at startup |
| `OnQuit` | Run code at shutdown |
| `OnConfig` | Run code after a config change |
| `Starter` | Choose how the server listens |
| `Metadata` | Attach metadata |
| `WorkflowTrigger`, `WorkflowAction` | Add workflow parts |
| `ProcessFileContentBeforeSend` | Change file content before send |
| `AuditEngine` | Write audit trails |
| `DirectoryService` | Search directory users |

The official guide also lists `CSSFunc` for generated CSS. The cached source at
the baseline commit defines `CSS` only.

## How plugins load

The startup path in `cmd/main.go` runs these steps in order:

1. Initialize the environment, logger, and config.
2. Discover runtime plugins with `extension.Discovery()`.
3. Parse the embedded plugin list with `extension.InitPluginList(...)`.
4. Initialize the workflow engine.
5. Check that a starter plugin exists.
6. Run `Onload` callbacks.
7. Register HTTP endpoints.
8. Build the router and start the server.

Compiled plugins arrive through blank imports in `server/plugin/index.go`. The
baseline commit imports 41 plugin packages there. `embed.go` embeds that file
with `//go:embed`. The extension registry parses the imports and classifies
them as OSS, enterprise, or custom plugins. `cmd/main.go` also blanks-imports
`server/plugin`, which runs each plugin's `init()` function.

Runtime plugins arrive through ZIP discovery. See
[runtime plugins](filestash-plugin-runtime.md).

Check the `/about` page to see the active plugins. The page also shows the
commit hash, the binary hash, and the configuration hash.

## Plugin categories

The [plugin inventory](https://www.filestash.app/docs/plugin/) groups plugins
as follows:

| Category | Purpose |
| --- | --- |
| Authentication | Set the user identity |
| Authorisation | Set the actions and the visible paths |
| Storage | Connect a storage system |
| Themes | Change the look and feel |
| Viewer Apps | Open more file formats |
| Server | Choose HTTP, HTTPS, TOR, and other starters |
| Configuration | Choose where configuration lives |
| Search | Handle search |
| Thumbnail | Generate thumbnails |
| Transcoding | Convert file formats |
| Office | Open office documents |
| Security and Compliance | Tighten security |
| Workflow and Automation | Trigger and run actions |
| Other | Hold plugins outside the other groups |

Source folder names do not always match the inventory labels. Storage plugins
use `plg_backend_*`. Viewer and editor plugins use `plg_application_*`,
`plg_editor_*`, and `plg_widget_*`. There are no `plg_storage_*` or
`plg_frontend_*` folders at the baseline commit.

## Choose an approach

Use this order when you plan a change:

1. Check the [configuration guide](https://www.filestash.app/docs/guide/configuration.html).
    Many needs need no code.
2. Check the [plugin inventory](https://www.filestash.app/docs/plugin/) for an
    existing plugin.
3. Use a runtime plugin for CSS, a favicon, a frontend patch, or a viewer.
4. Use a runtime WASM plugin for bounded authorisation, authentication, HTTP
    endpoints, middleware, and lifecycle hooks.
5. Use a compiled plugin when you need the full core surface or direct access
    to Go libraries.

The README states the rule plainly: "code is the power-user path, there are no
code options".

## No-code options

The docs describe several code-free paths:

- Inline access control with allowed operations, chroot jails, allow lists,
  and read-only folders.
- RBAC through `plg_middleware_rbac`, installed from the settings pane.
- Policy delegation through `plg_authorisation_cerbos` or
  `plg_authorisation_iam`.
- A virtual filesystem that combines storages under one path tree.
- Authentication templates that map IDP attributes to paths and roles.
- Environment values through `plg_config_env` and shared config through
  `plg_config_s3`.

See [plugin development](filestash-plugin-development.md) for build steps and
[plugin limitations](filestash-plugin-limitations.md) for the boundaries.

## Source map

| Subject | Location |
| --- | --- |
| Core interfaces | `server/pkg/core/` |
| Public plugin aliases | `server/common/index.go` |
| Hook registry | `server/pkg/kernel/plugin.go` |
| Driver registry | `server/pkg/kernel/backend.go` |
| Plugin list | `server/plugin/index.go` |
| Embedded list | `embed.go` |
| Compiled plugin examples | `server/plugin/plg_*` |
| Runtime discovery | `server/pkg/extension/discovery.go` |
| Runtime manifest | `server/pkg/extension/index.go` |
| Runtime cookbook | `server/plugin/plg_runtime_cookbook/` |
| Rust SDK | `server/pkg/extension/sdk/rust/` |
| Startup sequence | `cmd/main.go` |

All paths are relative to
[the Filestash repository](https://github.com/mickael-kerjean/filestash).

[source-commit]: https://github.com/mickael-kerjean/filestash/tree/283d75bad7b799ab6233a32a0d5d038c5d2ed3cd
