package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"time"
)

var noncePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func ValidateDevicePublicKey(encoded string) error {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("invalid public key encoding")
	}
	if len(raw) != 65 || raw[0] != 4 {
		return fmt.Errorf("public key must be uncompressed P-256")
	}
	x := new(big.Int).SetBytes(raw[1:33])
	y := new(big.Int).SetBytes(raw[33:65])
	if !elliptic.P256().IsOnCurve(x, y) {
		return fmt.Errorf("public key is not on P-256")
	}
	return nil
}

func VerifyDeviceRequest(publicKeyEncoded, method, path string, body []byte, timestamp, nonce, signatureEncoded string) error {
	rawKey, err := base64.StdEncoding.DecodeString(publicKeyEncoded)
	if err != nil || len(rawKey) != 65 || rawKey[0] != 4 {
		return fmt.Errorf("invalid device public key")
	}
	x := new(big.Int).SetBytes(rawKey[1:33])
	y := new(big.Int).SetBytes(rawKey[33:65])
	if !elliptic.P256().IsOnCurve(x, y) {
		return fmt.Errorf("invalid device public key")
	}
	if !noncePattern.MatchString(nonce) {
		return fmt.Errorf("invalid nonce")
	}
	parsedTimestamp, err := time.Parse("2006-01-02T15:04:05Z", timestamp)
	if err != nil {
		return fmt.Errorf("invalid timestamp")
	}
	if delta := time.Since(parsedTimestamp); delta > 5*time.Minute || delta < -5*time.Minute {
		return fmt.Errorf("timestamp outside window")
	}
	signature, err := base64.StdEncoding.DecodeString(signatureEncoded)
	if err != nil {
		return fmt.Errorf("invalid signature encoding")
	}
	bodyHash := sha256.Sum256(body)
	message := method + "\n" + path + "\n" + base64.StdEncoding.EncodeToString(bodyHash[:]) + "\n" + timestamp + "\n" + nonce
	digest := sha256.Sum256([]byte(message))
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}
	if !ecdsa.VerifyASN1(pub, digest[:], signature) {
		return fmt.Errorf("signature verification failed")
	}
	return nil
}
