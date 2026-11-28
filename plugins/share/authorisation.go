//go:build fts5 || filestash

// This file is Filestash glue. Copy this package into a Filestash checkout.
package share

import (
	. "github.com/mickael-kerjean/filestash/server/common"
)

// authorisation applies the share mode to file operations.
type authorisation struct{}

// Ls checks a directory listing request.
func (authorisation) Ls(ctx *App, path string) error {
	return checkShareOperation(ctx, OpLs, path)
}

// Cat checks a file read request.
func (authorisation) Cat(ctx *App, path string) error {
	return checkShareOperation(ctx, OpCat, path)
}

// Stat checks a file metadata request.
func (authorisation) Stat(ctx *App, path string) error {
	return checkShareOperation(ctx, OpStat, path)
}

// Mkdir checks a directory create request.
func (authorisation) Mkdir(ctx *App, path string) error {
	return checkShareOperation(ctx, OpMkdir, path)
}

// Rm checks a delete request.
func (authorisation) Rm(ctx *App, path string) error {
	return checkShareOperation(ctx, OpRm, path)
}

// Mv checks a move request for both paths.
func (authorisation) Mv(ctx *App, from string, to string) error {
	return checkShareOperation(ctx, OpMv, from, to)
}

// Save checks a file write request.
func (authorisation) Save(ctx *App, path string) error {
	return checkShareOperation(ctx, OpSave, path)
}

// Touch checks a file create request.
func (authorisation) Touch(ctx *App, path string) error {
	return checkShareOperation(ctx, OpTouch, path)
}

// checkShareOperation allows every operation that has no share in the request.
// It applies the stored share mode when a share is present.
func checkShareOperation(ctx *App, op Operation, paths ...string) error {
	if ctx.Share.Id == "" {
		return nil
	}
	mode := ModeFromFlags(ctx.Share.CanRead, ctx.Share.CanWrite, ctx.Share.CanUpload)
	if err := mode.Allows(op); err != nil {
		return err
	}
	for _, path := range paths {
		if !PathWithin(ctx.Share.Path, path) {
			return ErrPathOutside
		}
	}
	return nil
}
