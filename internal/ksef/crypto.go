package ksef

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
)

// EncryptTokenOAEP encrypts `token|timestampMs` with MF RSA public key (OAEP SHA-256).
// certificateDERB64 is the Base64 DER certificate from /security/public-key-certificates.
func EncryptTokenOAEP(certificateDERB64, token string, timestampMs int64) (encryptedB64 string, err error) {
	der, err := base64.StdEncoding.DecodeString(certificateDERB64)
	if err != nil {
		return "", fmt.Errorf("decode cert: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		// some payloads may be raw SPKI; try PKIX
		pub, err2 := x509.ParsePKIXPublicKey(der)
		if err2 != nil {
			return "", fmt.Errorf("parse cert: %w", err)
		}
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return "", fmt.Errorf("not RSA public key")
		}
		return encryptOAEP(rsaPub, token, timestampMs)
	}
	rsaPub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return "", fmt.Errorf("cert is not RSA")
	}
	return encryptOAEP(rsaPub, token, timestampMs)
}

func encryptOAEP(pub *rsa.PublicKey, token string, timestampMs int64) (string, error) {
	payload := fmt.Sprintf("%s|%d", token, timestampMs)
	cipher, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, []byte(payload), nil)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(cipher), nil
}
