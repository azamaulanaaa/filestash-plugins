//go:build fts5 || filestash

// SPDX-License-Identifier: MIT

package s3stream

import "github.com/mickael-kerjean/filestash/server/common"

// LoginForm returns the admin form for the s3_stream backend.
func (b S3Stream) LoginForm() common.Form {
	return common.Form{
		Elmnts: []common.FormElement{
			{
				Name:  "type",
				Type:  "hidden",
				Value: backendType,
			},
			{
				Name:        "endpoint",
				Type:        "text",
				Placeholder: "https://s3.example.com",
				Description: "S3 endpoint URL. Leave empty for AWS.",
			},
			{
				Name:        "region",
				Type:        "text",
				Placeholder: "us-east-1",
				Description: "AWS region for the S3 client.",
			},
			{
				Name:        "access_key_id",
				Type:        "text",
				Description: "Static access key. Leave empty to use the AWS credential chain.",
			},
			{
				Name:        "secret_access_key",
				Type:        "password",
				Description: "Static secret key for the access key.",
			},
			{
				Name:        "session_token",
				Type:        "password",
				Description: "Session token for temporary static keys.",
			},
			{
				Name:        "profile",
				Type:        "text",
				Description: "Shared credentials profile name.",
			},
			{
				Name:        "role_arn",
				Type:        "text",
				Description: "Assume this role before S3 calls.",
			},
			{
				Name:        "external_id",
				Type:        "text",
				Description: "External ID for the assumed role.",
			},
			{
				Name:        "role_session_name",
				Type:        "text",
				Placeholder: "filestash-s3-stream",
				Description: "Session name for the assumed role.",
			},
			{
				Name:        "path_style",
				Type:        "enable",
				Default:     false,
				Description: "Use path-style bucket addresses.",
			},
			{
				Name:        "encryption_key",
				Type:        "password",
				Description: "Base64 32-byte key for SSE-C. Leave empty to turn SSE-C off.",
			},
			{
				Name:        "list_timeout",
				Type:        "number",
				Default:     30,
				Description: "List timeout in seconds. The default is 30.",
			},
		},
	}
}
