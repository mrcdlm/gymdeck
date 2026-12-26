package auth

import (
	"crypto/aes"
	"crypto/cipher"
)

// box verschlüsselt Geheimnisse für die Datenbank mit AES-256-GCM. Der Zweck (z. B. "totp:<Benutzer>")
// wird mitgeprüft: Ein Eintrag lässt sich nicht unbemerkt zu einem anderen Benutzer kopieren.
type box struct{ aead cipher.AEAD }

func newBox(key []byte) (*box, error) {
	if len(key) == 0 {
		return nil, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return &box{aead}, err
}

func (b *box) seal(purpose string, plain []byte) []byte {
	return b.aead.Seal(nil, nil, plain, []byte(purpose))
}

func (b *box) open(purpose string, sealed []byte) ([]byte, error) {
	return b.aead.Open(nil, nil, sealed, []byte(purpose))
}
