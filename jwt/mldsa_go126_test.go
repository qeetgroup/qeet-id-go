//go:build !go1.27

package jwt

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMLDSANeedsGo127(t *testing.T) {
	ec := newSigner(t, "ec")
	akp := map[string]string{
		"kty": "AKP", "alg": algMLDSA65, "use": "sig", "kid": "pq65",
		"pub": base64.RawURLEncoding.EncodeToString(make([]byte, 1952)),
	}
	is := newIssuerServer(t, true, ec.jwk(), akp)
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	header := b64(map[string]any{"alg": algMLDSA65, "kid": "pq65"})
	sig := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("s", 3309)))
	token := header + "." + b64(is.claims(clk.Now())) + "." + sig
	if _, err := v.Verify(ctx, token); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("ML-DSA on Go 1.26: %v, want ErrUnsupportedAlgorithm", err)
	}
}
