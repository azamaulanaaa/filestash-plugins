# Share modal patch plugin

This plugin changes the Filestash share modal at runtime.
The ZIP holds one `patch` module named `index.diff`.
The module changes `public/assets/pages/filespage/modal_share.js`.
This plugin adds no WASM module and no backend code.
The backend share plugin is in `plugins/share/`.

## Upstream baseline

The diff applies to one Filestash tree.
That tree has SHA `283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`.
Test the plugin against that exact tree.

## Modal changes

The modal offers two modes.

- `view` sets `can_read` to true, `can_write` to false, and `can_upload` to false.
- `edit` sets `can_read`, `can_write`, and `can_upload` to true.

The backend limits edit mode on one file to content changes.
The modal shows one expiry input.
The input sends `YYYY-MM-DD`, or an empty value for no expiry.
The modal has no password field.
The modal has no email proof or code proof.
The modal has no custom slug input.

## Request contract

The modal sends a `PUT` request to `api/share/{id}`.
The URL path carries a random route key.
The request body carries these fields:

| Field | Value |
| --- | --- |
| `path` | The existing core path value |
| `expire` | `YYYY-MM-DD`, or an empty string for no expiry |
| `mode` | `view` or `edit` |
| `can_read` | `true` in both modes |
| `can_write` | `false` in `view`, `true` in `edit` |
| `can_upload` | `false` in `view`, `true` in `edit` |

The body carries no `id` and no `slug`.
The modal does not send an id or a slug in the request.
The backend reads `mode` and sets the three flags itself.

## Link id

The backend generates the id with `crypto/rand`.
The backend returns `{"id": "..."}` from the create request.
The modal reads that id from the response.
The modal builds the share URL as `/s/{id}`.
The backend rejects short ids and custom slugs from a client.
The modal makes the route key with `crypto.getRandomValues` on 16 bytes.
The key has 22 base64url characters.
The backend replaces that key with its own id.
Links from before this plugin keep their ids.
Those links keep working when the ids are short.
Deploy this ZIP with the backend share plugin.
The core handler does not generate ids.

## Install

1. Run `plugins/share-modal/build.sh`.
2. Copy `plugins/share-modal/share-modal.zip` into the plugin directory.
3. Restart Filestash.
4. Open `/about` and find the plugin.

The code uses `$FILESTASH_PATH/state/plugins/` as the plugin directory.
Without `FILESTASH_PATH`, the directory is `data/state/plugins/`.
Do not unpack the ZIP.
Remove the ZIP and restart the server to disable the plugin.

## Build checks

The build script downloads the source tree at the baseline SHA.
The script checks the patch with `git apply --check`.
The script packs `manifest.json` and `index.diff` into the ZIP.
The script compares the ZIP entries with the manifest entrypoints.
The build stops when a check fails.
