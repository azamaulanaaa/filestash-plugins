# OIDC plugin decisions

This document answers the twelve questions in `oidc-plugin-design.md`.
It gives one default answer and one reason for each question.
It marks the answers that need a human check.
The design document stays unchanged.

## Answers

1. **Compiled plugin.** Answer: yes. Reason: the flow needs Go crypto and
    direct network calls. Human check: yes, for the rebuild cost.

2. **Registration name.** Answer: `oidc`. Reason: this is an open plugin.
    Human check: no.

3. **Refresh and hybrid flows.** Answer: no. The flow uses the authorization
    code flow with PKCE. Reason: this slice stays small. Human check: no.

4. **User and role claims.** Answer: `user` takes `preferred_username`, then
    `email`, then `sub`. `role` takes `groups` joined with commas.
    Reason: these sources match the design. Human check: yes.

5. **Raw claims.** Answer: return the mapped keys and the raw claims.
    Blocked names for tokens, secrets, and state stay out.
    Reason: templates need both forms. Human check: no.

6. **Static endpoints.** Answer: yes. Reason: a deployment can skip discovery.
    Human check: no.

7. **Token library.** Answer: the Go standard library with RS256.
    No new dependency enters `go.mod`. Reason: a human can review all code.
    Human check: yes, for ES256 and other algorithms.

8. **State key.** Answer: the admin sets `state_key` through an ENV template.
    Rotation needs a new value and a restart. Reason: no key store exists.
    Human check: yes.

9. **Provider logout.** Answer: no. Reason: this slice does not keep
    `id_token_hint`. Human check: no.

10. **Several providers.** Answer: no. Reason: the core selects one auth type.
    Human check: no.

11. **Lifetime and skew.** Answer: state lifetime 600 seconds, clock skew
    30 seconds, scope `openid profile email`. Reason: the ssoref cookie
    lasts 600 seconds. Human check: yes.

12. **Target commit.** Answer: no exact commit. Test against the deployed
    commit. Reason: this repository holds no Filestash tree.
    Human check: yes.

## New open questions

1. **Original state keys.** Answer: no. The flow protects the encrypted
    `oidc` value only. Reason: the core handles the other keys.
    Human check: yes.

2. **Userinfo call.** Answer: no. The flow uses ID token claims.
    Reason: the first slice stays small. Human check: yes.

## Scope notes

- The package checks RS256 ID tokens only.
- The userinfo call stays out of this slice.
- The state helper protects the encrypted payload. It does not sign the
  other state keys.
