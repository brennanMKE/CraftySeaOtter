// Package jwt_test checks the guidance for github.com/golang-jwt/jwt/v5.
package jwt_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var key = []byte("0123456789abcdef0123456789abcdef")

func keyFunc(*jwt.Token) (any, error) { return key, nil }

func sign(t *testing.T, c jwt.Claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func in(d time.Duration) *jwt.NumericDate { return jwt.NewNumericDate(time.Now().Add(d)) }

// A token without exp never expires, unless the parser requires one.
func TestExpirationIsOptional(t *testing.T) {
	tok := sign(t, jwt.RegisteredClaims{Subject: "u1"})
	valid := jwt.WithValidMethods([]string{"HS256"})
	if _, err := jwt.ParseWithClaims(tok, &jwt.RegisteredClaims{}, keyFunc, valid); err != nil {
		t.Errorf("default: %v; the card says it is accepted", err)
	}
	_, err := jwt.ParseWithClaims(tok, &jwt.RegisteredClaims{}, keyFunc, valid, jwt.WithExpirationRequired())
	if !errors.Is(err, jwt.ErrTokenRequiredClaimMissing) {
		t.Errorf("WithExpirationRequired: %v", err)
	}
}

// An empty issuer or audience list, such as from an unset variable, turns the
// check off instead of failing.
func TestEmptyExpectationDisablesCheck(t *testing.T) {
	tok := sign(t, jwt.RegisteredClaims{Issuer: "other", Audience: jwt.ClaimStrings{"other"}, ExpiresAt: in(time.Hour)})
	parse := func(o ...jwt.ParserOption) error {
		_, err := jwt.ParseWithClaims(tok, &jwt.RegisteredClaims{}, keyFunc, o...)
		return err
	}
	var unset []string
	if err := parse(); err != nil {
		t.Errorf("no options: %v", err)
	}
	if err := parse(jwt.WithIssuer(""), jwt.WithAudience(unset...)); err != nil {
		t.Errorf("empty options: %v; the card says the check is off", err)
	}
	if err := parse(jwt.WithAudience("")); err == nil {
		t.Error("WithAudience of one empty string accepted another audience")
	}
	if err := parse(jwt.WithIssuer("me")); !errors.Is(err, jwt.ErrTokenInvalidIssuer) {
		t.Errorf("issuer: %v", err)
	}
	if err := parse(jwt.WithAudience("me")); !errors.Is(err, jwt.ErrTokenInvalidAudience) {
		t.Errorf("audience: %v", err)
	}
}

var errRole = errors.New("no role")

type v4Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func (c v4Claims) Valid() error { return errRole }

type v5Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func (c v5Claims) Validate() error { return errRole }

// Custom validation written for v4 still compiles, and v5 never calls it.
func TestValidMethodIsIgnored(t *testing.T) {
	tok := sign(t, jwt.RegisteredClaims{ExpiresAt: in(time.Hour)})
	if _, err := jwt.ParseWithClaims(tok, &v4Claims{}, keyFunc); err != nil {
		t.Errorf("Valid: %v; the card says it is not called", err)
	}
	if _, err := jwt.ParseWithClaims(tok, &v5Claims{}, keyFunc); !errors.Is(err, errRole) {
		t.Errorf("Validate: %v", err)
	}
	// The standard claims are still checked beside Validate.
	old := sign(t, jwt.RegisteredClaims{ExpiresAt: in(-time.Hour)})
	if _, err := jwt.ParseWithClaims(old, &v5Claims{}, keyFunc); !errors.Is(err, jwt.ErrTokenExpired) {
		t.Errorf("expired with Validate: %v", err)
	}
}

// ErrTokenExpired does not mean that everything else was right.
func TestExpiredHidesOtherErrors(t *testing.T) {
	tok := sign(t, jwt.RegisteredClaims{Audience: jwt.ClaimStrings{"other"}, ExpiresAt: in(-time.Minute)})
	_, err := jwt.ParseWithClaims(tok, &jwt.RegisteredClaims{}, keyFunc, jwt.WithAudience("me"))
	if !errors.Is(err, jwt.ErrTokenExpired) || !errors.Is(err, jwt.ErrTokenInvalidAudience) {
		t.Errorf("error %v; the card says both are reported", err)
	}
	// Parsing again without the time check finds the other error alone.
	_, err = jwt.ParseWithClaims(tok, &jwt.RegisteredClaims{}, keyFunc, jwt.WithAudience("me"), jwt.WithLeeway(24*time.Hour))
	if errors.Is(err, jwt.ErrTokenExpired) || !errors.Is(err, jwt.ErrTokenInvalidAudience) {
		t.Errorf("with leeway: %v", err)
	}
	// A bad signature is reported before any claim.
	_, err = jwt.ParseWithClaims(tok+"x", &jwt.RegisteredClaims{}, keyFunc)
	if err == nil || errors.Is(err, jwt.ErrTokenExpired) {
		t.Errorf("forged and expired: %v", err)
	}
}

// MapClaims decodes numbers as float64, so large ids change.
func TestMapClaimsNumbers(t *testing.T) {
	const id = int64(9007199254740993) // 1<<53 + 1
	tok := sign(t, jwt.MapClaims{"uid": id})
	m := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(tok, m, keyFunc); err != nil {
		t.Fatal(err)
	}
	if f, ok := m["uid"].(float64); !ok || int64(f) == id {
		t.Errorf("uid is %T %v; the card says a rounded float64", m["uid"], m["uid"])
	}
	var s struct {
		UID int64 `json:"uid"`
		jwt.RegisteredClaims
	}
	if _, err := jwt.ParseWithClaims(tok, &s, keyFunc); err != nil || s.UID != id {
		t.Errorf("struct: %d, %v", s.UID, err)
	}
}

// The none algorithm, and an HS256 token signed with an RSA public key, fail
// even without WithValidMethods, so the card does not list them.
func TestAlgorithmConfusionFails(t *testing.T) {
	s, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jwt.Parse(s, keyFunc); err == nil {
		t.Error("alg none was accepted")
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s, err = jwt.New(jwt.SigningMethodHS256).SignedString(x509.MarshalPKCS1PublicKey(&priv.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jwt.Parse(s, func(*jwt.Token) (any, error) { return &priv.PublicKey, nil }); err == nil {
		t.Error("HS256 with a public key was accepted")
	}
}

// The options of the card's example.
func TestExample(t *testing.T) {
	parser := jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("me"), jwt.WithAudience("api"), jwt.WithExpirationRequired())
	tok := sign(t, jwt.RegisteredClaims{Issuer: "me", Audience: jwt.ClaimStrings{"api"}, ExpiresAt: in(time.Hour)})
	var claims jwt.RegisteredClaims
	if _, err := parser.ParseWithClaims(tok, &claims, keyFunc); err != nil {
		t.Error(err)
	}
}
