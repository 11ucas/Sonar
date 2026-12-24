package rcloneconf

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// rclone's obscure key is a fixed AES-128 key shared by all rclone configs.
// The obscured value is base64url(ciphertext) where ciphertext contains a
// random 16-byte IV followed by the AES-CTR encrypted plaintext.
var cryptKey = []byte{
	0x9c, 0x93, 0x5b, 0x48, 0x73, 0x0a, 0x55, 0x4d,
	0x6b, 0xfd, 0x7c, 0x63, 0xc8, 0x86, 0xa9, 0x2b,
	0xd3, 0x90, 0x19, 0x8e, 0xb8, 0x12, 0x8a, 0xfb,
	0xf4, 0xde, 0x16, 0x2b, 0x8b, 0x95, 0xf6, 0x38,
}

// Obscure encodes x the same way rclone config stores obscured secret fields.
func Obscure(x string) (string, error) {
	block, err := aes.NewCipher(cryptKey)
	if err != nil {
		return "", err
	}
	plaintext := []byte(x)
	out := make([]byte, aes.BlockSize+len(plaintext))
	iv := out[:aes.BlockSize]
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", fmt.Errorf("generate obscure IV: %w", err)
	}
	cipher.NewCTR(block, iv).XORKeyStream(out[aes.BlockSize:], plaintext)
	return base64.RawURLEncoding.EncodeToString(out), nil
}

// Reveal decodes an rclone obscured value. It matches rclone's fs/config/obscure
// Reveal implementation and error behavior.
func Reveal(x string) (string, error) {
	ciphertext, err := base64.RawURLEncoding.DecodeString(x)
	if err != nil {
		return "", fmt.Errorf("base64 decode failed when revealing password - is it obscured?: %w", err)
	}
	if len(ciphertext) < aes.BlockSize {
		return "", errors.New("input too short when revealing password - is it obscured?")
	}
	block, err := aes.NewCipher(cryptKey)
	if err != nil {
		return "", err
	}
	iv := ciphertext[:aes.BlockSize]
	buf := append([]byte(nil), ciphertext[aes.BlockSize:]...)
	cipher.NewCTR(block, iv).XORKeyStream(buf, buf)
	return string(buf), nil
}

// DecodeSecret reveals an obscured rclone value. Values that are empty or are
// not valid obscured strings (plain text credentials written by hand or by
// older tools) are returned unchanged. It never fails and never logs secrets.
func DecodeSecret(raw string) (value string, obscured bool) {
	if raw == "" {
		return "", false
	}
	candidate := strings.TrimSpace(raw)
	if candidate == "" {
		return raw, false
	}
	plain, err := Reveal(candidate)
	if err != nil || !plausiblePlaintext(plain) {
		return raw, false
	}
	return plain, true
}

func plausiblePlaintext(value string) bool {
	if value == "" {
		return true
	}
	if !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return false
		}
		if r == 0x7f || r == utf8.RuneError {
			return false
		}
	}
	return true
}
