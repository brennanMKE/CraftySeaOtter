# `openid/appauth-ios`

Card `efcc7e5e4c05c22101ac8f4bd1d9e09212ee92f89b6f2a7743de100d6a61e908`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: AppAuth-iOS
summary: iOS and macOS SDK for communicating with OAuth 2.0 and OpenID Connect providers.
status: active
license: Apache-2.0
repo: https://github.com/openid/AppAuth-iOS
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - objective-c
    - swift
  platform:
    - ios
    - ipados
    - macos
    - tvos
    - watchos
keywords:
  - oauth
  - oidc
```

## Release

```text
commit: 4f9e72bbebe597420d014e4a24ea154bc45adb77
date: 2026-12-03T21:13:44Z
notes_url: https://github.com/openid/AppAuth-iOS/releases/tag/3.1.0
previous:
  -
    commit: a972daac82d449d58ab119e91c68153e29ddac33
    date: 2026-08-24T23:16:56Z
    tag: 3.0.0
  -
    commit: a7caeda164dc5108bf4649472b28a5af65dc6f33
    date: 2026-06-12T17:43:44Z
    tag: 2.1.0
  -
    commit: 145104f5ea9d58ae21b60add007c33c1cc0c948e
    date: 2025-04-23T13:34:24Z
    tag: 2.0.0
  -
    commit: 2781038865a80e2c425a1da12cc1327bcd56501f
    date: 2024-11-26T01:35:07Z
    tag: 1.7.6
  -
    commit: c89ed571ae140f8eb1142735e6e23d7bb8c34cb2
    date: 2024-04-22T23:07:41Z
    tag: 1.7.5
tag: 3.1.0
```

## Install

```text
-
  command: swift package add-dependency https://github.com/openid/AppAuth-iOS --from 3.1.0
  ecosystem: swift
```

## Guidance

```text
avoid_when:
  - Only Sign in with Apple or passkeys: platform:apple/authenticationservices does these without a package
integration:
  config:
    - Issuer URL of the provider, the app's client id and a redirect URL of its own. An app can't keep a client secret
pitfalls:
  - Providers replace the refresh token on use. If you save OIDAuthState only after sign-in, the user is signed out later. Save it in stateChangeDelegate's didChange; the delegate is weak and isn't archived, so set it again after restoring
  - When a refresh fails, performAction passes the expired access token together with the error. Check the error first
  - isAuthorized is true for an expired token and offline. It is false only after the provider refused a refresh
  - The ID token's signature isn't verified, by design. A server that receives the token must verify it with the provider's keys
  - If you exchange the code yourself, pass originalAuthorizationResponse:, or the nonce isn't checked. A configuration made from two endpoints needs issuer: too, or a token of any issuer passes. Discovery sets it
source: evaluator
use_when:
  - Signing in to an OAuth 2 or OpenID Connect provider from an app through the system browser, with PKCE and token refresh
written_for_release: 3.1.0
```

## Minimal example

```text
final class Tokens: NSObject, OIDAuthStateChangeDelegate {
    func didChange(_ state: OIDAuthState) { save(state) } // to the keychain
}
state.stateChangeDelegate = tokens // weak: keep tokens alive
state.performAction { accessToken, _, error in
    guard error == nil, let accessToken else { return signInAgainOrRetry(error) }
    call(api, with: accessToken)
}
```
