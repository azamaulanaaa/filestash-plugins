//go:build fts5 || filestash

package oidc

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	common "github.com/mickael-kerjean/filestash/server/common"
)

var (
	flowMutex  sync.Mutex
	flowCache  = map[string]*Flow{}
	flowClient = &http.Client{Timeout: 10 * time.Second}
)

// Plugin connects the OIDC flow to the Filestash authentication hook.
type Plugin struct{}

func init() {
	common.Hooks.Register.AuthenticationMiddleware("oidc", Plugin{})
	common.Hooks.Register.OnConfig(clearFlowCache)
}

// Setup returns the admin form for the plugin.
func (Plugin) Setup() common.Form {
	return common.Form{
		Elmnts: []common.FormElement{
			{
				Name:        "banner",
				Type:        "hidden",
				Description: `This plugin signs users in through an OpenID Connect provider. Set the issuer, client ID, client secret, redirect URI, and state key. The plugin checks RS256 ID tokens and maps the claims to session attributes.`,
			},
			{
				Name:  "type",
				Type:  "hidden",
				Value: "oidc",
			},
			{
				Name:        "issuer",
				Type:        "text",
				Required:    true,
				Placeholder: "https://issuer.example",
				Description: "The issuer URL. The plugin reads the discovery document from it.",
			},
			{
				Name:        "client_id",
				Type:        "text",
				Required:    true,
				Description: "The client ID from the provider.",
			},
			{
				Name:        "client_secret",
				Type:        "password",
				Required:    true,
				Description: "The client secret from the provider.",
			},
			{
				Name:        "redirect_uri",
				Type:        "text",
				Required:    true,
				Description: "The full callback URL. Use /api/session/auth/ on the Filestash host.",
			},
			{
				Name:        "scope",
				Type:        "text",
				Placeholder: "openid profile email",
				Description: "The scopes to request. The default is openid profile email.",
			},
			{
				Name:        "claim_user",
				Type:        "text",
				Placeholder: "preferred_username",
				Description: "The claim for the user name. The default is preferred_username.",
			},
			{
				Name:        "claim_id",
				Type:        "text",
				Placeholder: "sub",
				Description: "The claim for the user ID. The default is sub.",
			},
			{
				Name:        "claim_email",
				Type:        "text",
				Placeholder: "email",
				Description: "The claim for the email. The default is email.",
			},
			{
				Name:        "claim_role",
				Type:        "text",
				Placeholder: "groups",
				Description: "The claim for the role. The default is groups.",
			},
			{
				Name:        "state_key",
				Type:        "password",
				Required:    true,
				Description: "The secret that encrypts the login state. Use at least 16 characters.",
			},
			{
				Name:        "endpoints",
				Type:        "text",
				Description: "Optional JSON with the keys authorization, token, jwks, and userinfo.",
			},
			{
				Name:        "token_auth",
				Type:        "select",
				Value:       "basic",
				Opts:        []string{"basic", "post"},
				Description: "The client authentication method at the token endpoint.",
			},
			{
				Name:        "clock_skew",
				Type:        "number",
				Placeholder: "30",
				Description: "The allowed clock difference in seconds. The default is 30.",
			},
			{
				Name:        "state_lifetime",
				Type:        "number",
				Placeholder: "600",
				Description: "The state age limit in seconds. The default is 600.",
			},
		},
	}
}

// EntryPoint redirects the browser to the provider.
func (Plugin) EntryPoint(idpParams map[string]string, req *http.Request, res http.ResponseWriter) error {
	flow, err := flowFor(idpParams)
	if err != nil {
		common.Log.Debug("oidc: cannot build the flow: %s", err.Error())
		return common.ErrAuthenticationFailed
	}

	original := req.URL.Query().Get("state")
	address, err := flow.AuthorizationURL(original)
	if err != nil {
		common.Log.Debug("oidc: cannot build the authorization URL: %s", err.Error())
		return common.ErrAuthenticationFailed
	}

	http.Redirect(res, req, address, http.StatusSeeOther)
	return nil
}

// Callback checks the provider response and returns session attributes.
func (Plugin) Callback(formData map[string]string, idpParams map[string]string, res http.ResponseWriter) (map[string]string, error) {
	flow, err := flowFor(idpParams)
	if err != nil {
		common.Log.Debug("oidc: cannot build the flow: %s", err.Error())
		return nil, common.ErrAuthenticationFailed
	}

	attributes, err := flow.Callback(context.Background(), formData["state"], formData["code"])
	if err != nil {
		common.Log.Debug("oidc: cannot complete the callback: %s", err.Error())
		return nil, common.ErrAuthenticationFailed
	}

	return attributes, nil
}

func flowFor(params map[string]string) (*Flow, error) {
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, NewError(CodeConfig, "The plugin config has an invalid form.")
	}

	key := string(encoded)
	flowMutex.Lock()
	flow, ok := flowCache[key]
	flowMutex.Unlock()
	if ok {
		return flow, nil
	}

	keys := &HTTPKeyStore{Client: flowClient}
	adapter, err := NewExampleAdapter(params, flowClient, keys)
	if err != nil {
		return nil, err
	}

	err = adapter.Flow.Config.Check()
	if err != nil {
		return nil, err
	}

	keys.Endpoint = adapter.Flow.Endpoints.JWKS
	flow = &adapter.Flow

	flowMutex.Lock()
	if cached, ok := flowCache[key]; ok {
		flow = cached
	} else {
		flowCache[key] = flow
	}
	flowMutex.Unlock()

	return flow, nil
}

func clearFlowCache() {
	flowMutex.Lock()
	flowCache = map[string]*Flow{}
	flowMutex.Unlock()
}
