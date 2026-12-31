# ADR 011: Use secure server-side browser sessions

## Status

Accepted

## Context

The product is a browser-based application with a Go backend. It needs straightforward authentication without JWT issuance or refresh handling.

## Decision

Use server-side sessions carried in secure, HttpOnly browser cookies. Protect state-changing requests against CSRF and enforce ownership authorization on every protected request.

## Consequences

- The backend holds authentication state; the frontend does not handle bearer tokens.
- Production cookie settings require HTTPS and an appropriate SameSite policy.
- A request from an old tab cannot use a different account's session. The tab returns to sign-in when it detects that its session ended.
- An unsaved expense draft stays in the tab. It is available after the same account signs in again.
- MFA and other account-security enhancements can be added later without replacing session authorization.
