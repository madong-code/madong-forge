// Package rsa mirrors the PHP RSAService: PKCS#1 v1.5 encryption with a
// PKCS#8 public PEM plus PKCS#1 private PEM, and SHA-256 PKCS#1 signatures.
// Login passwords arrive encrypted with the public key and decrypt here.
package rsa

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
)

// GenerateKeys returns a fresh key pair rendered as (privatePEM, publicPEM).
func GenerateKeys(bits int) (string, string, error) {
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return "", "", fmt.Errorf("rsa: generating the key pair: %w", err)
	}

	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})

	publicBytes, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", "", fmt.Errorf("rsa: marshaling the public key: %w", err)
	}

	publicPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicBytes,
	})

	return string(privatePEM), string(publicPEM), nil
}

// Encrypt encrypts plain with the public key and returns base64 ciphertext.
func Encrypt(plain, publicPEM string) (string, error) {
	key, err := parsePublic(publicPEM)
	if err != nil {
		return "", err
	}

	cipher, err := rsa.EncryptPKCS1v15(rand.Reader, key, []byte(plain))
	if err != nil {
		return "", fmt.Errorf("rsa: encrypting: %w", err)
	}

	return base64.StdEncoding.EncodeToString(cipher), nil
}

// Decrypt decodes base64 ciphertext and decrypts it with the private key.
func Decrypt(cipherBase64, privatePEM string) (string, error) {
	key, err := parsePrivate(privatePEM)
	if err != nil {
		return "", err
	}

	cipher, err := base64.StdEncoding.DecodeString(cipherBase64)
	if err != nil {
		return "", fmt.Errorf("rsa: decoding the ciphertext: %w", err)
	}

	plain, err := rsa.DecryptPKCS1v15(rand.Reader, key, cipher)
	if err != nil {
		return "", fmt.Errorf("rsa: decrypting: %w", err)
	}

	return string(plain), nil
}

// Sign returns the base64 SHA-256 PKCS#1 v1.5 signature of data.
func Sign(data, privatePEM string) (string, error) {
	key, err := parsePrivate(privatePEM)
	if err != nil {
		return "", err
	}

	digest := sha256.Sum256([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("rsa: signing: %w", err)
	}

	return base64.StdEncoding.EncodeToString(sig), nil
}

// Verify checks the base64 SHA-256 PKCS#1 v1.5 signature of data.
func Verify(data, sigBase64, publicPEM string) (bool, error) {
	key, err := parsePublic(publicPEM)
	if err != nil {
		return false, err
	}

	sig, err := base64.StdEncoding.DecodeString(sigBase64)
	if err != nil {
		return false, fmt.Errorf("rsa: decoding the signature: %w", err)
	}

	digest := sha256.Sum256([]byte(data))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		if errors.Is(err, rsa.ErrVerification) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

func parsePublic(publicPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(publicPEM))
	if block == nil {
		return nil, errors.New("rsa: the public PEM isn't valid")
	}

	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("rsa: parsing the public key: %w", err)
	}

	rsaKey, ok := key.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("rsa: the public key isn't RSA")
	}

	return rsaKey, nil
}

func parsePrivate(privatePEM string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(privatePEM))
	if block == nil {
		return nil, errors.New("rsa: the private PEM isn't valid")
	}

	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("rsa: parsing the private key: %w", err)
	}

	return key, nil
}
