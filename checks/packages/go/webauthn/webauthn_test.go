// Package webauthn_test checks the guidance for github.com/go-webauthn/webauthn
// with a software authenticator.
package webauthn_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

type user struct {
	id    []byte
	creds []webauthn.Credential
}

func (u *user) WebAuthnID() []byte                         { return u.id }
func (u *user) WebAuthnName() string                       { return "ann" }
func (u *user) WebAuthnDisplayName() string                { return "Ann" }
func (u *user) WebAuthnCredentials() []webauthn.Credential { return u.creds }

type device struct {
	rp   virtualwebauthn.RelyingParty
	auth virtualwebauthn.Authenticator
	cred virtualwebauthn.Credential
}

func newWebAuthn(t *testing.T, change func(*webauthn.Config)) *webauthn.WebAuthn {
	t.Helper()
	c := &webauthn.Config{RPID: "example.com", RPDisplayName: "Example", RPOrigins: []string{"https://example.com"}}
	if change != nil {
		change(c)
	}
	w, err := webauthn.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// register enrols a synced passkey and returns its owner and device.
func register(t *testing.T, w *webauthn.WebAuthn) (*user, *device) {
	t.Helper()
	u := &user{id: []byte("user-1")}
	d := &device{
		rp: virtualwebauthn.RelyingParty{ID: "example.com", Name: "Example", Origin: "https://example.com"},
		auth: virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{
			UserHandle: u.id, BackupEligible: true, BackupState: true,
		}),
		cred: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
	opts, session, err := w.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := virtualwebauthn.ParseAttestationOptions(text(t, opts))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := protocol.ParseCredentialCreationResponseBytes([]byte(virtualwebauthn.CreateAttestationResponse(d.rp, d.auth, d.cred, *parsed)))
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.CreateCredential(u, *session, resp)
	if err != nil {
		t.Fatal(err)
	}
	u.creds = []webauthn.Credential{*c}
	return u, d
}

func text(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// answer signs a login challenge.
func (d *device) answer(t *testing.T, opts *protocol.CredentialAssertion) *protocol.ParsedCredentialAssertionData {
	t.Helper()
	parsed, err := virtualwebauthn.ParseAssertionOptions(text(t, opts))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := protocol.ParseCredentialRequestResponseBytes([]byte(virtualwebauthn.CreateAssertionResponse(d.rp, d.auth, d.cred, *parsed)))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// An answered challenge verifies again until the caller deletes the session, and
// by default the session has no expiry.
func TestSessionIsTheCallersJob(t *testing.T) {
	w := newWebAuthn(t, nil)
	u, d := register(t, w)
	opts, session, err := w.BeginLogin(u)
	if err != nil {
		t.Fatal(err)
	}
	if !session.Expires.IsZero() {
		t.Errorf("expires %v; the card says it is not set", session.Expires)
	}
	resp := d.answer(t, opts)
	for i := range 2 {
		if _, err := w.ValidateLogin(u, *session, resp); err != nil {
			t.Errorf("use %d: %v; the card says a replay verifies", i+1, err)
		}
	}

	w = newWebAuthn(t, func(c *webauthn.Config) {
		c.Timeouts.Login.Enforce = true
		c.Timeouts.Registration.Enforce = true
	})
	if _, s, err := w.BeginRegistration(u); err != nil || s.Expires.IsZero() {
		t.Errorf("registration with Enforce: %v", err)
	}
	opts, session, err = w.BeginLogin(u)
	if err != nil || session.Expires.IsZero() {
		t.Fatalf("with Enforce: expires %v, %v", session.Expires, err)
	}
	resp = d.answer(t, opts)
	session.Expires = time.Now().Add(-time.Second)
	if _, err := w.ValidateLogin(u, *session, resp); err == nil {
		t.Error("an expired session was accepted")
	}
}

// A sign count that goes backwards is no error, only a flag.
func TestCloneWarningIsNoError(t *testing.T) {
	w := newWebAuthn(t, nil)
	u, d := register(t, w)
	login := func(count uint32) *webauthn.Credential {
		t.Helper()
		opts, session, err := w.BeginLogin(u)
		if err != nil {
			t.Fatal(err)
		}
		d.cred.Counter = count
		c, err := w.ValidateLogin(u, *session, d.answer(t, opts))
		if err != nil {
			t.Fatalf("count %d: %v; the card says no error", count, err)
		}
		return c
	}
	c := login(10)
	if c.Authenticator.CloneWarning || c.Authenticator.SignCount != 10 {
		t.Fatalf("first: %+v", c.Authenticator)
	}
	// Without saving the returned credential nothing is noticed.
	if login(3).Authenticator.CloneWarning {
		t.Error("warned without the stored count")
	}
	u.creds[0] = *c
	if !login(3).Authenticator.CloneWarning {
		t.Error("no warning; the card says CloneWarning is set")
	}
}

// Touch alone passes unless user verification is required.
func TestUserVerification(t *testing.T) {
	w := newWebAuthn(t, nil)
	u, d := register(t, w)
	d.auth.Options.UserNotVerified = true
	opts, session, err := w.BeginLogin(u)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ValidateLogin(u, *session, d.answer(t, opts)); err != nil {
		t.Errorf("default: %v; the card says it passes", err)
	}
	opts, session, err = w.BeginLogin(u, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ValidateLogin(u, *session, d.answer(t, opts)); err == nil {
		t.Error("required: accepted without verification")
	}
}

// Storing only the id, key and count breaks synced passkeys.
func TestFlagsMustBeStored(t *testing.T) {
	w := newWebAuthn(t, nil)
	u, d := register(t, w)
	full := u.creds[0]
	try := func(c webauthn.Credential) error {
		t.Helper()
		u.creds = []webauthn.Credential{c}
		opts, session, err := w.BeginLogin(u)
		if err != nil {
			t.Fatal(err)
		}
		_, err = w.ValidateLogin(u, *session, d.answer(t, opts))
		return err
	}
	err := try(webauthn.Credential{ID: full.ID, PublicKey: full.PublicKey, Authenticator: full.Authenticator})
	if err == nil || !strings.Contains(err.Error()+text(t, err), "Backup Eligible") {
		t.Errorf("without flags: %v; the card says it fails", err)
	}
	var back webauthn.Credential
	if err := json.Unmarshal([]byte(text(t, full)), &back); err != nil {
		t.Fatal(err)
	}
	if err := try(back); err != nil {
		t.Errorf("stored as JSON: %v", err)
	}
}

// The relying party id has no scheme or port, and an IP address is refused.
func TestRPID(t *testing.T) {
	for _, id := range []string{"127.0.0.1", "https://example.com", "localhost:8080"} {
		_, err := webauthn.New(&webauthn.Config{RPID: id, RPDisplayName: "x", RPOrigins: []string{"http://" + id}})
		if err == nil {
			t.Errorf("%s was accepted", id)
		}
	}
	if _, err := webauthn.New(&webauthn.Config{RPID: "localhost", RPDisplayName: "x", RPOrigins: []string{"http://localhost:8080"}}); err != nil {
		t.Error(err)
	}
}

// The 0.18 forms of the options, which are functions where maps were.
func TestOptions(t *testing.T) {
	w := newWebAuthn(t, nil)
	var custom webauthn.RegistrationOption = func(o *protocol.PublicKeyCredentialCreationOptions) error { return nil }
	_, _, err := w.BeginRegistration(&user{id: []byte("u")}, custom,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExtensions(webauthn.WithExtensionCredProps()))
	if err != nil {
		t.Error(err)
	}
}
