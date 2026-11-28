//go:build fts5 || filestash

// This file is Filestash glue. Copy this package into a Filestash checkout.
// The fts5 tag is set by the Filestash build. The filestash tag is optional.
package share

import (
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"

	. "github.com/mickael-kerjean/filestash/server/common"
	servermiddleware "github.com/mickael-kerjean/filestash/server/middleware"
	"github.com/mickael-kerjean/filestash/server/pkg/files"
	"github.com/mickael-kerjean/filestash/server/pkg/frontend"
	pkgmiddleware "github.com/mickael-kerjean/filestash/server/pkg/middleware"
	"github.com/mickael-kerjean/filestash/server/pkg/session"
	coreshare "github.com/mickael-kerjean/filestash/server/pkg/share"
	"github.com/mickael-kerjean/filestash/server/pkg/token"
)

func init() {
	Hooks.Register.HttpEndpoint(registerRoutes)
	Hooks.Register.AuthorisationMiddleware(authorisation{})
	Hooks.Register.Middleware(blockFileChange)
}

// registerRoutes adds the plugin handlers before the core share routes.
// gorilla/mux uses the first matching route. The plugin paths shadow core paths.
func registerRoutes(router *mux.Router) error {
	api := WithBase("/api/share")

	router.HandleFunc(api, pkgmiddleware.NewMiddlewareChain(listHandler, []Middleware{
		servermiddleware.ApiHeaders,
		servermiddleware.SecureHeaders,
		servermiddleware.SecureOrigin,
		servermiddleware.SessionStart,
		servermiddleware.LoggedInOnly,
		pkgmiddleware.PluginInjector,
	})).Methods("GET")

	router.HandleFunc(api+"/{share}", pkgmiddleware.NewMiddlewareChain(upsertHandler, []Middleware{
		servermiddleware.ApiHeaders,
		servermiddleware.SecureHeaders,
		servermiddleware.SecureOrigin,
		servermiddleware.BodyParser,
		servermiddleware.CanManageShare,
		pkgmiddleware.PluginInjector,
	})).Methods("PUT")

	router.HandleFunc(api+"/{share}", pkgmiddleware.NewMiddlewareChain(deleteHandler, []Middleware{
		servermiddleware.ApiHeaders,
		servermiddleware.SecureHeaders,
		servermiddleware.SecureOrigin,
		servermiddleware.CanManageShare,
		pkgmiddleware.PluginInjector,
	})).Methods("DELETE")

	router.HandleFunc(api+"/{share}/proof", pkgmiddleware.NewMiddlewareChain(proofNotAvailable, []Middleware{
		servermiddleware.ApiHeaders,
		servermiddleware.SecureHeaders,
		servermiddleware.SecureOrigin,
		servermiddleware.RateLimiter,
		servermiddleware.BodyParser,
		pkgmiddleware.PluginInjector,
	})).Methods("POST")

	router.HandleFunc(WithBase("/s/{share}"), pkgmiddleware.NewMiddlewareChain(
		frontend.ServeFrontofficeHandler,
		[]Middleware{
			servermiddleware.IndexHeaders,
			servermiddleware.SecureHeaders,
			pkgmiddleware.PluginInjector,
		},
	)).Methods("GET")

	router.PathPrefix(WithBase("/s/{share}")).Handler(pkgmiddleware.NewMiddlewareChain(
		coreshare.WebdavHandler,
		[]Middleware{
			coreshare.WebdavBlacklist,
			startShareSession,
			webdavModeGuard,
			pkgmiddleware.PluginInjector,
		},
	))
	return nil
}

// proofNotAvailable rejects a proof request with HTTP 404.
// It does not call the core proof handler.
func proofNotAvailable(_ *App, res http.ResponseWriter, _ *http.Request) {
	SendErrorResult(res, ProofRouteError())
}

// startShareSession builds a session from the share context.
// It skips the core proof check in share.FromRequest.
// The URL carries the secret. No proof value is required.
func startShareSession(fn HandlerFunc) HandlerFunc {
	return func(ctx *App, res http.ResponseWriter, req *http.Request) {
		if !Config.Get("features.share.enable").Bool() {
			SendErrorResult(res, NewError("Administrator disabled the share feature", 405))
			return
		}
		shareID := mux.Vars(req)["share"]
		if shareID == "" {
			SendErrorResult(res, ErrNotValid)
			return
		}
		s, err := coreshare.ShareGet(shareID)
		if err != nil {
			SendErrorResult(res, err)
			return
		}
		link := Link{
			Mode:      readModeMarker(shareID),
			Password:  s.Password,
			Users:     s.Users,
			Expire:    s.Expire,
			CanRead:   s.CanRead,
			CanWrite:  s.CanWrite,
			CanUpload: s.CanUpload,
		}
		mode, expire := link.Normalize()
		if err := CheckExpiry(expire, time.Now()); err != nil {
			SendErrorResult(res, err)
			return
		}
		s.CanRead, s.CanWrite, s.CanUpload = mode.Flags()
		s.Password = nil
		s.Users = nil
		ctx.Share = s
		ctx.Authorization = token.From(req)
		ctx.Session, err = session.FromRequest(req, ctx)
		if err != nil {
			SendErrorResult(res, err)
			return
		}
		ctx.Backend, err = files.NewBackend(ctx, ctx.Session)
		if err != nil {
			SendErrorResult(res, err)
			return
		}
		fn(ctx, res, req)
	}
}

// webdavModeGuard applies the mode to WebDAV methods.
// Edit on a file blocks every method that changes the file tree.
// The client changes file content with POST on /api/files/cat.
func webdavModeGuard(fn HandlerFunc) HandlerFunc {
	return func(ctx *App, res http.ResponseWriter, req *http.Request) {
		if ctx.Share.Id == "" {
			SendErrorResult(res, ErrPermissionDenied)
			return
		}
		mode := ModeFromFlags(ctx.Share.CanRead, ctx.Share.CanWrite, ctx.Share.CanUpload)
		if mode.BlocksWebdavMethod(strings.ToUpper(req.Method)) {
			SendErrorResult(res, ErrPermissionDenied)
			return
		}
		fn(ctx, res, req)
	}
}

// blockFileChange stops the remove and move file endpoints for a single file.
// FileRm and FileMv check only permissions.CanEdit.
// WebdavFs also calls the backend without the authorisation hooks.
func blockFileChange(fn HandlerFunc) HandlerFunc {
	return func(ctx *App, res http.ResponseWriter, req *http.Request) {
		if ctx.Share.Id != "" {
			mode := ModeFromFlags(ctx.Share.CanRead, ctx.Share.CanWrite, ctx.Share.CanUpload)
			method := strings.ToUpper(req.Method)
			if mode.BlocksFileChange(req.URL.Path) || (mode == ModeEditFile && (method == "DELETE" || method == "MOVE")) {
				SendErrorResult(res, ErrPermissionDenied)
				return
			}
		}
		fn(ctx, res, req)
	}
}
