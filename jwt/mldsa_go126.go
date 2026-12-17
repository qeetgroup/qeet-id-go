//go:build !go1.27

package jwt

import "errors"

// errMLDSAUnavailable is ML-DSA on a Go release without crypto/mldsa.
var errMLDSAUnavailable = errors.New("ML-DSA needs Go 1.27 or later")

// mldsaVerifier refuses: crypto/mldsa arrived in Go 1.27.
func mldsaVerifier(string, []byte) (func(input, sig []byte) bool, error) {
	return nil, errMLDSAUnavailable
}
