//go:build fts5 || filestash

// SPDX-License-Identifier: MIT

package s3stream

import "github.com/mickael-kerjean/filestash/server/common"

func init() {
	common.Backend.Register(backendType, S3Stream{})
}
