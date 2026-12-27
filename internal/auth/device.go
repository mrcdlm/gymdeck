package auth

import (
	"crypto/rand"
	"encoding/base64"

	"github.com/mrcdlm/gymdeck/internal/store"
)

// Ein bekanntes Gerät war schon einmal angemeldet und trägt dafür ein Kennzeichen. Es gibt keinen Zugang, sondern
// nur eine eigene Bremse: Fremde, die ein Konto mit Fehlversuchen überziehen, halten so den Besitzer nicht auf.

// KnownDevice liefert das Kennzeichen für dieses Gerät. Ein gültiges bleibt, damit erneutes Anmelden keine
// frische Bremse bringt. Leer ohne GYMDECK_SECRET_KEY.
func (s *Service) KnownDevice(userID string, c Client) string {
	if s.box == nil {
		return ""
	}
	if s.deviceID(userID, c) != "" {
		return c.Device
	}
	return base64.RawURLEncoding.EncodeToString(s.box.seal(devicePurpose(userID), []byte(rand.Text())))
}

// deviceID ist leer, wenn das Gerät für diesen Benutzer unbekannt ist.
func (s *Service) deviceID(userID string, c Client) string {
	if s.box == nil || c.Device == "" {
		return ""
	}
	sealed, err := base64.RawURLEncoding.DecodeString(c.Device)
	if err != nil {
		return ""
	}
	id, err := s.box.open(devicePurpose(userID), sealed)
	if err != nil {
		return ""
	}
	return string(id)
}

func devicePurpose(userID string) string { return "geraet:" + userID }

// loginKey zählt Fehlversuche je bekanntem Gerät, alle anderen gemeinsam je Name. u ist leer, wenn es den Namen nicht gibt.
func (s *Service) loginKey(name string, u store.User, c Client) throttleKey {
	if id := s.deviceID(u.ID, c); id != "" {
		return throttleKey{"geraet:" + id, limitAccount}
	}
	return throttleKey{"name:" + name, limitAccount}
}
