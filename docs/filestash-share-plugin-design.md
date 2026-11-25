# Design: link-only file sharing as a Filestash plugin

## Interpretation and scope

The user selects one interpretation for "proper share file".
The design builds link-only file sharing as a Filestash plugin.
The share URL grants access.
Anyone with that URL can open the link.
No password, proof step, email proof, code proof, or SMTP config exists here.
The frontend modal change belongs to a separate issue.
That issue adds a runtime ZIP patch module.
The patch omits the custom slug input.
This document covers the backend plugin only.

## Source baseline

I read the upstream `master` tree on 2026-11-25.
The tree has SHA `283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`.
All source paths below are relative to
[the Filestash repository](https://github.com/mickael-kerjean/filestash).
The local branch `feat/share` adds the four documents listed at the end.
It points at commit `7d418bb`.
Test a plugin against the exact commit that you deploy.
The `/about` page shows the commit hash of a running build.

## Share feature in the current source

The core ships the share feature in `server/pkg/share/`.
`server/common/index.go` exports `ShareAll`, `ShareList`, `ShareDelete`, and
`ShareUpsert`.
It does not export `ShareGet` or the proof helpers.
A compiled plugin can import `server/pkg/share` directly.

### Data model

`server/pkg/core/share.go` defines `core.Share`.
Its JSON fields are `id`, `auth`, `path`, `password`, `users`, `expire`,
`can_read`, `can_write`, and `can_upload`.
The Go field `Backend` has the tag `json:"-"`.

`server/pkg/share/db.go` creates the SQLite store at `DB_PATH/share.sql`.
It uses `sql.Open("sqlite3", ...)` and `DB.SetMaxOpenConns(1)`.
It creates two tables:

- `Share`: `id`, `related_backend`, `related_path`, `params`, `auth`.
- `Verification`: `key`, `code`, `expire`, with a ten-minute default.

`ShareUpsert` in `server/pkg/share/model.go` writes policy into `params` as JSON.
The `expire` field uses `json:"expire,omitempty"`.
A nil expiry stays out of that JSON.
`ShareUpsertHandler` in `server/pkg/share/handler.go` parses `expire` only when
the body value is not empty.
`ShareIsValid` in `server/pkg/share/share.go` returns nil for a nil expiry.
It returns `NewError("Link has expired", 410)` after the stored time.
`server/pkg/permissions/index.go` maps `CanRead`, `CanEdit`, and `CanUpload`
to `CanRead`, `CanWrite`, and `CanUpload` on `core.Share`.

### API routes

`server.Build` in `server/routes.go` registers every core share route.
The calls use `WithBase`, so a configured base path still works.

| Route | Method | Handler |
| --- | --- | --- |
| `/api/share` | GET | `share.ShareListHandler` |
| `/api/share/{share}` | PUT | `share.ShareUpsertHandler` |
| `/api/share/{share}` | DELETE | `share.ShareDeleteHandler` |
| `/api/share/{share}/proof` | POST | `share.ShareVerifyProofHandler` |
| `/s/{share}` | GET | `frontend.ServeFrontofficeHandler` |
| `/s/{share}` prefix | any | `share.WebdavHandler` |

`server/routes.go` supplies these middleware chains.

- List: `ApiHeaders`, `SecureHeaders`, `SecureOrigin`, `SessionStart`,
  `LoggedInOnly`, `PluginInjector`.
- Upsert: `ApiHeaders`, `SecureHeaders`, `SecureOrigin`, `BodyParser`,
  `CanManageShare`, `PluginInjector`.
- Delete: `ApiHeaders`, `SecureHeaders`, `SecureOrigin`, `CanManageShare`,
  `PluginInjector`.
- Proof: `ApiHeaders`, `SecureHeaders`, `SecureOrigin`, `RateLimiter`,
  `BodyParser`, `PluginInjector`.
- Page: `IndexHeaders`, `SecureHeaders`, `PluginInjector`.
- WebDAV: `WebdavBlacklist`, `SessionStart`, `PluginInjector`.

No config switch disables these routes.
`server/routes.go` registers them on every start.

`CanManageShare` comes from `server/pkg/share/middleware.go`.
It reads the `share` mux variable.
It compares `s.Backend` with `GenerateID(ctx.Session)`.
It also checks that `s.Path` starts with the session root.
`ShareUpsertHandler` calls `files.NewBackend` and `backend.Stat(path)`.
It then calls `Stat` on each registered authorisation middleware.

### Link id and guessability

`public/assets/lib/random.js` defines `randomString(size)`.
It picks each character from `alphabet`, a list of 61 letters and digits.
It uses `Math.random()` for each pick.
`public/assets/pages/filespage/modal_share.js` sets `state.slug = randomString(7)`.
A default core id has 7 characters from 61 symbols.
That gives about 3.1 trillion combinations.
The source does not use a cryptographic random generator.
The modal also accepts a custom `url` value.
It strips characters outside `[0-9A-Za-z\-]`.
`Math.random()` and custom slugs are weak.

The plugin generates each new id with a cryptographic random generator.
It uses at least 128 bits of entropy.
For example, 22 base64url characters carry 132 bits.
The plugin rejects a caller-supplied short slug or custom slug.
It returns an error for a weak slug.
The separate modal patch issue omits the custom slug input.
The patched modal does not send a slug.
Treat the URL as the secret and share it with care.

### Expiry and modes

The core store accepts an empty expiry.
A link with no expiry stays valid until the owner deletes it.
An expired link returns HTTP 410 from `ShareIsValid`.

| Mode | Target | can_read | can_write | can_upload |
| --- | --- | --- | --- | --- |
| View | file or folder | true | false | false |
| Edit | one file | true | true | false |
| Edit | folder | true | true | true |

`FileSave` in `server/pkg/files/handler_save.go` needs `permissions.CanEdit(ctx)`.
`FileRm` and `FileMv` need `permissions.CanEdit(ctx)` only.
`WebdavHandler` in `server/pkg/share/webdav_handler.go` needs `CanUpload`
for `PUT`, `LOCK`, and `UNLOCK`.
`WebdavHandler` denies WebDAV `PUT` for edit mode on one file.
Content changes use `/api/files/cat` POST instead.

### Access path and proof

`session.Start` in `server/pkg/session/middleware.go` calls `share.FromRequest`.
`share.FromRequest` in `server/pkg/share/from.go` loads the share record.
It checks `features.share.enable` and the expiry.
It reads proof from the encrypted cookie and from Basic auth.
It returns HTTP 400 when required proof is missing.

A compiled plugin can bypass that check.
It must not call `session.Start` on the shadowed share routes.
It loads the record with `share.ShareGet` from `server/pkg/share/model.go`.
It sets `ctx.Share` with nil `Password` and nil `Users`.
It calls `session.FromRequest` from `server/pkg/session/from.go`.
That function decrypts `Share.Auth` with `SECRET_KEY_DERIVATE_FOR_USER`.
It writes the session map and sets `session["path"]` to `Share.Path`.
`files.NewBackend` in `server/pkg/files/index.go` builds the rooted backend.
`share.WebdavHandler` then maps methods through the permission helpers.

## Hooks, events, and routes that the plugin must use

### Hook names

`server/pkg/kernel/plugin.go` defines the `Hooks.Register` names.
`server/common/index.go` aliases `Hooks` into the plugin namespace.

| Hook name | Use in this design |
| --- | --- |
| `Hooks.Register.HttpEndpoint` | Shadow the core share routes |
| `Hooks.Register.AuthorisationMiddleware` | Check storage operations |
| `Hooks.Register.Middleware` | Stop delete and rename requests |
| `Hooks.Register.Onload` | Declare config fields |
| `Hooks.Register.OnConfig` | React to config changes |
| `Hooks.Register.OnQuit` | Close plugin resources |

The authorisation hook takes `IAuthorisation` from `server/pkg/core/`.
`HttpEndpoint` takes `func(*mux.Router) error`.
`Middleware` takes the `Middleware` type from `server/pkg/core/http.go`.
The lifecycle hooks each take `func()`.
This design does not use `Hooks.Register.WorkflowTrigger`.
This design does not use `Hooks.Register.WorkflowAction`.
This design does not use `Hooks.Register.CSS`, `Favicon`, or `StaticPatch`.
`Hooks.Register.Static` is for backward compatibility.
Do not use it for new work.

`cmd/main.go` calls `Hooks.Get.HttpEndpoint()` before `server.Build(router)`.
A plugin route at a core path therefore matches before the core route.
This order is a source fact, not a stable API promise.
The design uses this order to shadow the core share routes.

`PluginInjector` in `server/pkg/middleware/index.go` applies registered middleware.
`NewMiddlewareChain` runs the list in reverse order.
The first name in a route list becomes the outer wrapper.
`PluginInjector` is the inner wrapper on every share route above.

### Event names

The source has no share-specific workflow event.
The workflow trigger names come from `server/pkg/workflow/trigger/`.

- `event` from `fileaction_name` in `fileaction.go`.
- `watch` from `filewatch_name` in `filewatch.go`.
- `schedule` from `cron_name` in `schedule.go`.
- `webhook` from `webhook_name` in `webhook.go`.

The `event` trigger offers these values in its form datalist:
`ls`, `cat`, `mkdir`, `mv`, `rm`, `touch`, `save`, and `stat`.
The source shows one inconsistency in `fileaction.go`.
`hookAuthorisation.Save` emits `stat`.
`hookAuthorisation.Stat` emits `save`.
This design registers no workflow trigger.

The WASM runtime uses other lifecycle event names.
`server/pkg/extension/discovery.go` checks `capability_on_init`,
`capability_on_changes`, and `capability_on_destroy`.
The adapter calls `on_init`, `on_changes`, and `on_destroy`.
This design uses none of those events.

### Routes that the plugin must shadow

The plugin registers these exact paths with `Hooks.Register.HttpEndpoint`.
Every path uses `WithBase`.

| Route | Method | Behavior |
| --- | --- | --- |
| `/api/share` | GET | List links |
| `/api/share/{share}` | PUT | Create or update a link |
| `/api/share/{share}` | DELETE | Delete a link |
| `/api/share/{share}/proof` | POST | Return HTTP 404 |
| `/s/{share}` | GET | Serve the share page |
| `/s/{share}` prefix | any | Serve WebDAV |

Register `/s/{share}` with GET before the `/s/{share}` prefix route.
Gorilla mux matches the first registered route.

A plugin route at a core path changes behavior for all users.
There is no per-user switch for that route.
The plugin must preserve these behaviors:

- The middleware chains listed in the API route section.
- The `CanManageShare` ownership and root path checks.
- The `PathBuilder` and `backend.Stat` checks before a write.
- The `Auth` value from `token.From(req)` on each new link.
- The response format from `SendSuccessResult` and `SendErrorResult`.
- The SQLite schema in `server/pkg/share/db.go`.

## Choose the plugin form

The design uses a compiled Go plugin only.

| Form | Verdict | Factual reason |
| --- | --- | --- |
| Compiled plugin | Chosen | It can import `server/pkg/share` |
| Runtime ZIP plugin | Separate issue | Its patch omits the slug input |
| Runtime WASM plugin | Later work | It has no share host functions |

A compiled plugin reaches the whole Go process.
It can use `bcrypt` for any stored legacy hash.
It can read `share.sql` through the existing SQLite handle.
It can call `session.FromRequest` and `files.NewBackend`.
The cost is a new build and a new deployment for each change.
There is no sandbox around a compiled plugin.

WASM stays a documented option for later work.
`server/pkg/extension/adapter/http.go` registers routes with
`router.HandleFunc(rt.path, ...)` and `.Methods(rt.method)`.
That call matches an exact path.
It does not support mux variables or a path prefix.
A WASM module cannot serve the `/s/{share}` WebDAV tree.
`server/pkg/extension/adapter/index.go` exposes `app_body` and `app_session`.
It exposes no share context.
This design adds no WASM module.

## Design

### Package and build

Create the package `server/plugin/plg_share_proper`.
Add a blank import for it in `server/plugin/index.go`.
Build with the `fts5` tag from the local development guide.
Check that `/about` lists the plugin after a restart.

Declare plugin config inside `Hooks.Register.Onload`.
Use `Config.Get("features.share_proper.enable").Schema(...)`.
Do not replace the existing `features.share` fields.

| Config key | Default in source | Use |
| --- | --- | --- |
| `features.share.enable` | `true` | Gate for share access |
| `features.share.default_access` | `editor` | Default role in the core |
| `features.share.redirect` | empty | Redirect target in config |
| `general.secret_key` | random on first start | Session encryption |

The plugin adds its own fields under `features.share_proper`.
Keep the allowed modes in those fields.
Do not store a secret in plain config text.

### Components

1. **Route component.** Register `HttpEndpoint` at the six core paths.
    Apply `WithBase` to each path.
    Register `/s/{share}` with GET before the prefix route.
    Wrap each handler with the core middleware chain.
2. **Store component.** Write the share row and the mode marker in one
    statement. Call `ShareList` and `ShareDelete`.
    Import `server/pkg/share` to call `ShareGet`.
    Use `GenerateID(ctx.Session)` as the backend id.
    Use `PathBuilder(ctx, path)` before each write.
    Set `Password` and `Users` to nil on each write.
    Generate the share id with a cryptographic random generator.
    Use at least 128 bits of entropy.
    Reject a caller-supplied short slug or custom slug on create.
    Return an error for a weak slug.
3. **Mode component.** Map the selected mode to the three flags.
    View sets `can_read` true and the other two false.
    Edit on one file sets `can_read` and `can_write` true.
    Edit on a folder sets all three flags true.
4. **Access component.** Load the record with `share.ShareGet`.
    Check `features.share.enable` and `ShareIsValid`.
    Ignore any stored `Password` and `Users` values.
    Set `ctx.Share` with nil proof fields.
    Call `session.FromRequest` and `files.NewBackend`.
5. **Legacy component.** Treat a record with proof fields as view mode.
    Keep its expiry value.
    Override its flags to `can_read` true and the others false.
    Accept a short legacy id as a legacy exception.
6. **Policy component.** Implement all eight `IAuthorisation` methods.
    Return `nil` to allow an operation.
    Return `ErrPermissionDenied` to deny an operation.
    Deny `Rm` and `Mv` when `ctx.Share.CanUpload` is false.
7. **Method component.** Register `Middleware` for share requests.
    Stop `DELETE` and `MOVE` on `/api/files/rm` and `/api/files/mv`.
    Stop `DELETE` and `MOVE` on the `/s/{share}` WebDAV route.
8. **Proof route component.** Return HTTP 404 for every proof request.
9. **View component.** Keep the existing share modal for now.
    The separate issue adds the runtime ZIP patch.

### Data flow

1. The owner opens the share modal and sends a PUT request.
2. The plugin route matches before the core route at `/api/share/{share}`.
3. `CanManageShare` compares the share backend with the session id.
4. `BodyParser` fills `ctx.Body` from the request.
5. The plugin calls `PathBuilder` and `backend.Stat(path)`.
6. The mode component maps the selected mode to the three flags.
7. The store component rejects a weak caller-supplied slug.
8. The store component generates a strong share id.
9. The store component writes the share row and the mode marker in one statement.
10. The statement writes the flags, the expiry, and the mode marker into `params`.
11. The recipient opens `/s/{share}` with the link id.
12. The plugin loads the record with `share.ShareGet`.
13. The plugin checks enable and expiry, then ignores proof fields.
14. The plugin accepts a short legacy id for an older link.
15. The plugin sets `ctx.Share` and calls `session.FromRequest`.
16. `files.NewBackend` roots the backend at `Share.Path`.
17. The recipient reads files through the permission helpers.
18. An edit request calls `/api/files/cat` POST.
19. The method component stops delete and rename in single-file edit mode.
20. An expired link returns HTTP 410 from `ShareIsValid`.
21. A proof request to `/api/share/{share}/proof` returns HTTP 404.

### Permission needs

A compiled plugin runs inside the Filestash process.
It inherits the process permissions.
Grant only these needs:

- Read and write access to `DB_PATH/share.sql`.
- Read access to `general.secret_key` through the config store.
- No SMTP host and no mail config for the plugin.
- No extra filesystem mounts for the plugin itself.

This design declares no WASM permissions.
Later WASM work would use the manifest `permissions` list.

## Known limits

1. The core routes live in `server/routes.go`.
    No config switch disables them.
    The plugin must shadow all six paths.
2. Plugin routes register before core routes in `cmd/main.go`.
    A shadowing route changes behavior for all users.
    Test every shadowed path before deployment.
3. Shadowing depends on route order, not on a stable API promise.
    A future source change can break the plugin.
4. The proof route returns HTTP 404.
    Clients that expect a proof step will fail.
5. The URL is the only secret.
    `Math.random()` and custom slugs are weak.
    The plugin generates strong ids for new links.
    It rejects a weak caller-supplied slug.
    Old links with short ids stay valid as a legacy exception.
6. `WebdavHandler` needs `CanUpload` for `PUT`.
    `WebdavHandler` denies WebDAV `PUT` in single-file edit mode.
    The editor uses `/api/files/cat` POST for content changes.
7. `WebdavFs.RemoveAll` and `WebdavFs.Rename` call the backend directly.
    They do not call authorisation hooks.
    The method component must stop WebDAV `DELETE` and `MOVE`.
8. `ShareGet` is not in `server/common/index.go`.
    A direct import of `server/pkg/share` creates a source dependency.
9. `ShareList` uses a `LIKE` query on `related_path`.
    A path with SQL wildcard characters can match more links.
10. The store uses one SQLite connection.
    Long operations can block writes.
11. The secret key also protects sessions.
    A change to `general.secret_key` invalidates existing links.
12. No compatibility matrix exists in the source docs that I read.
    Test each plugin build against the deployed commit.

## Blocked items

None in the backend design.
The source exposes the hooks and functions that the components need.
The modal change belongs to a separate issue.

## Closed decisions

The user closed these choices:

1. Build link-only sharing as a Filestash plugin.
2. Omit all password, proof, email, code, and SMTP behavior.
3. Let anyone with the URL open the link.
4. Keep optional expiry and return HTTP 410 after expiry.
5. Use view and edit modes with the three core flags.
6. Keep old links and treat them as view mode.
    Accept their short ids as a legacy exception.
7. Shadow the six core routes and return HTTP 404 for proof.
8. Use the compiled plugin only.
9. Move the modal change to a separate runtime ZIP issue.
    That patch omits the custom slug input.
10. Generate new ids with a cryptographic random generator.
    Use at least 128 bits of entropy.
11. Reject a caller-supplied short slug or custom slug.

## Related documents

- [Plugin overview](filestash-plugins.md)
- [Plugin development](filestash-plugin-development.md)
- [Runtime plugins](filestash-plugin-runtime.md)
- [Plugin limitations](filestash-plugin-limitations.md)
