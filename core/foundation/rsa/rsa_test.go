package rsa_test

import (
	"madong/core/foundation/rsa"
	"strings"
	"testing"
)

func TestEncryptDecryptRoundtrip(t *testing.T) {
	privatePEM, publicPEM, err := rsa.GenerateKeys(2048)
	if err != nil {
		t.Fatalf("generating the key pair: %v", err)
	}

	if !strings.Contains(privatePEM, "BEGIN RSA PRIVATE KEY") {
		t.Fatalf("the private PEM isn't PKCS#1: %s", privatePEM)
	}

	if !strings.Contains(publicPEM, "BEGIN PUBLIC KEY") {
		t.Fatalf("the public PEM isn't SPKI: %s", publicPEM)
	}

	const password = "P@ssw0rd-登录密码"

	cipher, err := rsa.Encrypt(password, publicPEM)
	if err != nil {
		t.Fatalf("encrypting: %v", err)
	}

	plain, err := rsa.Decrypt(cipher, privatePEM)
	if err != nil {
		t.Fatalf("decrypting: %v", err)
	}

	if plain != password {
		t.Fatalf("roundtrip changed the password: %q", plain)
	}
}

func TestSignVerifyRoundtrip(t *testing.T) {
	privatePEM, publicPEM, err := rsa.GenerateKeys(2048)
	if err != nil {
		t.Fatalf("generating the key pair: %v", err)
	}

	const data = "payload-to-sign"

	sig, err := rsa.Sign(data, privatePEM)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}

	ok, err := rsa.Verify(data, sig, publicPEM)
	if err != nil {
		t.Fatalf("verifying: %v", err)
	}

	if !ok {
		t.Fatal("a genuine signature failed verification")
	}

	ok, err = rsa.Verify(data+"-tampered", sig, publicPEM)
	if err != nil {
		t.Fatalf("verifying the tampered payload: %v", err)
	}

	if ok {
		t.Fatal("a tampered payload passed verification")
	}
}

func TestDecryptRejectsGarbagePEM(t *testing.T) {
	if _, err := rsa.Decrypt("AAAA", "not a pem"); err == nil {
		t.Fatal("an invalid private PEM must fail")
	}

	if _, err := rsa.Encrypt("plain", "not a pem"); err == nil {
		t.Fatal("an invalid public PEM must fail")
	}
}
