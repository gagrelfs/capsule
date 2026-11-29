package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"io"
)

type Cipher struct {
	key []byte
}

func NewCipher(key []byte) *Cipher {
	cp := make([]byte, len(key))
	copy(cp, key)
	return &Cipher{key: cp}
}

func (c *Cipher) Encrypt(plain string) (string, string, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plain), nil)
	return hex.EncodeToString(ct), hex.EncodeToString(nonce), nil
}

func (c *Cipher) Decrypt(ctHex, nonceHex string) (string, error) {
	ct, err := hex.DecodeString(ctHex)
	if err != nil {
		return "", err
	}
	nonce, err := hex.DecodeString(nonceHex)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}