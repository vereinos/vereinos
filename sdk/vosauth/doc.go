// Package vosauth checks what the core signs for a module and runs the
// module's side of the sign-in, on the standard library only:
//
//   - call tokens of the endpoints /vos/* (VerifyCall, CallGuard, Reject),
//     with the steps of sdk/pflicht-endpunkte.md, section "Prüfung im Modul";
//   - ID tokens of the sign-in (VerifyIDToken, docs/module-anmeldung.md);
//   - the JWKS of the core (ParseJWKS, Cache) and its issuer from the
//     discovery document (Issuer);
//   - the authorization code flow with PKCE (NewSecret, AuthorizeURL,
//     ExchangeCode).
//
// Tokens are compact JWS with ES256, verified against the JWKS of the
// core. core/internal/modcall and core/internal/oidc are the models; a
// module never imports them, it imports this package. sdk/testdata/vos-call
// holds the vectors every check of call tokens must pass.
package vosauth
