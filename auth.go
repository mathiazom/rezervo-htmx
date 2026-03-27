package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// generateRandom returns n random bytes encoded as base64url.
func generateRandom(n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// codeChallenge computes the PKCE S256 code challenge from a verifier.
func codeChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// encryptToken encrypts plaintext with AES-256-GCM using key.
// Returns base64url(nonce + ciphertext).
func encryptToken(plaintext string, key []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// decryptToken decrypts a value produced by encryptToken.
func decryptToken(encoded string, key []byte) (string, error) {
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// pkcePayload is stored in the PKCE state cookie.
type pkcePayload struct {
	Verifier string `json:"v"`
	State    string `json:"s"`
	Expiry   int64  `json:"e"`
}

// signPKCE creates an HMAC-SHA256 signed cookie value for the PKCE flow.
func signPKCE(verifier, state string, key []byte) (string, error) {
	p := pkcePayload{
		Verifier: verifier,
		State:    state,
		Expiry:   time.Now().Add(10 * time.Minute).Unix(),
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

// verifyPKCE verifies and decodes a PKCE cookie value produced by signPKCE.
func verifyPKCE(value string, key []byte) (verifier, state string, err error) {
	idx := strings.LastIndex(value, ".")
	if idx < 0 {
		return "", "", errors.New("invalid pkce cookie format")
	}
	payload, sig := value[:idx], value[idx+1:]

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return "", "", errors.New("pkce cookie signature invalid")
	}

	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", "", err
	}
	var p pkcePayload
	if err := json.Unmarshal(data, &p); err != nil {
		return "", "", err
	}
	if time.Now().Unix() > p.Expiry {
		return "", "", errors.New("pkce cookie expired")
	}
	return p.Verifier, p.State, nil
}

// debugJWTClaims decodes the JWT payload for logging — never use for security decisions.
func debugJWTClaims(token string) string {
	parts := strings.SplitN(token, ".", 3)
	if len(parts) != 3 {
		return "(not a JWT)"
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "(decode error)"
	}
	return string(payload)
}

// jwtExpiry decodes a JWT payload (without verification) and returns the exp claim.
func jwtExpiry(token string) (time.Time, error) {
	parts := strings.SplitN(token, ".", 3)
	if len(parts) != 3 {
		return time.Time{}, errors.New("not a JWT")
	}
	// Try raw base64url, then padded
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payload, err = base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return time.Time{}, err
		}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, err
	}
	return time.Unix(claims.Exp, 0), nil
}
