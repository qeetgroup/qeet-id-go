//go:build go1.27

package jwt

import (
	"crypto/mldsa"
	"errors"
)

// errMLDSAUnavailable is ML-DSA on a Go release without crypto/mldsa.
var errMLDSAUnavailable = errors.New("ML-DSA needs Go 1.27 or later")

// mldsaVerifier returns a check of pure ML-DSA signatures, empty context
// (RFC 9964), by the alg public key raw.
func mldsaVerifier(alg string, raw []byte) (func(input, sig []byte) bool, error) {
	params := mldsa.MLDSA65()
	if alg == algMLDSA87 {
		params = mldsa.MLDSA87()
	}
	pub, err := mldsa.NewPublicKey(params, raw)
	if err != nil {
		return nil, err
	}
	return func(input, sig []byte) bool { return mldsa.Verify(pub, input, sig, nil) == nil }, nil
}
