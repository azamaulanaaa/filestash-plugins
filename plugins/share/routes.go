//go:build fts5 || filestash

// This file is Filestash glue. Copy this package into a Filestash checkout.
package share

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"
	coreshare "github.com/mickael-kerjean/filestash/server/pkg/share"
	"github.com/mickael-kerjean/filestash/server/pkg/token"

	"github.com/gorilla/mux"
)

// listHandler returns the share links of a path.
func listHandler(ctx *App, res http.ResponseWriter, req *http.Request) {
	if ctx.Share.Id != "" {
		SendErrorResult(res, ErrPermissionDenied)
		return
	}
	path, err := PathBuilder(ctx, req.URL.Query().Get("path"))
	if err != nil {
		SendErrorResult(res, err)
		return
	}
	shares, err := coreshare.ShareList(GenerateID(ctx.Session), path)
	if err != nil {
		Log.Debug("plugin::share action=list error=%q", err.Error())
		SendErrorResult(res, err)
		return
	}
	for i := range shares {
		shares[i].Path = "/" + strings.TrimPrefix(shares[i].Path, path)
		shares[i].Auth = ""
		if shares[i].Password != nil {
			shares[i].Password = NewString(coreshare.PASSWORD_DUMMY)
		}
	}
	SendSuccessResults(res, shares)
}

// upsertHandler stores a link with the mode and the expire value.
func upsertHandler(ctx *App, res http.ResponseWriter, req *http.Request) {
	requestedID := mux.Vars(req)["share"]
	if NewStringFromInterface(ctx.Body["id"]) != "" || NewStringFromInterface(ctx.Body["slug"]) != "" {
		SendErrorResult(res, NewError(ErrLinkIDSupplied.Error(), 400))
		return
	}
	_, getErr := coreshare.ShareGet(requestedID)
	if getErr != nil && getErr != ErrNotFound {
		SendErrorResult(res, getErr)
		return
	}
	creating := getErr == ErrNotFound
	shareID := requestedID
	if creating {
		if err := ValidateLinkID(requestedID); err != nil {
			SendErrorResult(res, NewError(err.Error(), 400))
			return
		}
		generated, err := NewLinkID()
		if err != nil {
			SendErrorResult(res, err)
			return
		}
		shareID = generated
	}
	path, err := PathBuilder(ctx, NewStringFromInterface(ctx.Body["path"]))
	if err != nil {
		SendErrorResult(res, err)
		return
	}
	backend, err := NewBackend(ctx, ctx.Session)
	if err != nil {
		SendErrorResult(res, err)
		return
	}
	info, err := backend.Stat(path)
	if err != nil {
		SendErrorResult(res, err)
		return
	}
	for _, auth := range Hooks.Get.AuthorisationMiddleware() {
		if err := auth.Stat(ctx, path); err != nil {
			SendErrorResult(res, ErrNotAuthorized)
			return
		}
	}

	mode, err := ParseMode(NewStringFromInterface(ctx.Body["mode"]), info.IsDir())
	if err != nil {
		SendErrorResult(res, NewError(err.Error(), 400))
		return
	}
	expire, err := ExpireFromDate(NewStringFromInterface(ctx.Body["expire"]), time.Now())
	if err != nil {
		SendErrorResult(res, NewError(err.Error(), 400))
		return
	}
	canRead, canWrite, canUpload := mode.Flags()
	share := Share{
		Id:        shareID,
		Auth:      token.From(req),
		Backend:   GenerateID(ctx.Session),
		Path:      path,
		Expire:    expire,
		CanRead:   canRead,
		CanWrite:  canWrite,
		CanUpload: canUpload,
	}
	params, err := json.Marshal(struct {
		Expire    *int64 `json:"expire,omitempty"`
		CanRead   bool   `json:"can_read"`
		CanWrite  bool   `json:"can_write"`
		CanUpload bool   `json:"can_upload"`
		Mode      string `json:"plg_share_mode"`
	}{
		Expire:    expire,
		CanRead:   canRead,
		CanWrite:  canWrite,
		CanUpload: canUpload,
		Mode:      mode.Marker(),
	})
	if err != nil {
		SendErrorResult(res, err)
		return
	}
	if coreshare.DB == nil {
		SendErrorResult(res, NewError("share store is not ready", 500))
		return
	}
	if _, err := coreshare.DB.Exec(`
        INSERT INTO Share(id, related_backend, related_path, params, auth)
        VALUES($1, $2, $3, $4, $5)
        ON CONFLICT(id) DO UPDATE SET related_backend = $2, related_path = $3, params = $4
    `, shareID, share.Backend, path, string(params), share.Auth); err != nil {
		Log.Debug("plugin::share action=upsert error=%q", err.Error())
		SendErrorResult(res, err)
		return
	}
	SendSuccessResult(res, struct {
		Id string `json:"id"`
	}{Id: shareID})
}

// readModeMarker returns the plugin mode from the share params JSON.
// An empty value marks a link that the plugin did not create.
func readModeMarker(id string) string {
	if coreshare.DB == nil {
		return ""
	}
	var raw []byte
	if err := coreshare.DB.QueryRow("SELECT params FROM Share WHERE id = ?", id).Scan(&raw); err != nil {
		return ""
	}
	params := map[string]interface{}{}
	if err := json.Unmarshal(raw, &params); err != nil {
		return ""
	}
	marker, _ := params[ModeMarkerKey].(string)
	return marker
}

// deleteHandler removes a share link.
func deleteHandler(ctx *App, res http.ResponseWriter, req *http.Request) {
	shareID := mux.Vars(req)["share"]
	if err := coreshare.ShareDelete(shareID); err != nil {
		Log.Debug("plugin::share action=delete error=%q", err.Error())
		SendErrorResult(res, err)
		return
	}
	SendSuccessResult(res, nil)
}
