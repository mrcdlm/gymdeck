package auth

import (
	"crypto/hmac"
	"crypto/sha1" // von RFC 6238 und den gängigen Apps vorgegeben, hier nicht angreifbar
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	totpPeriod    = 30
	totpSecretLen = 20
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&0xf:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// matchTOTP prüft den aktuellen Code und je einen davor und danach, falls die Uhren leicht abweichen.
func matchTOTP(secret []byte, code string, now time.Time) (step int64, ok bool) {
	current := now.Unix() / totpPeriod
	for s := current - 1; s <= current+1; s++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

func totpURI(secret []byte, user string) string {
	q := url.Values{"secret": {b32.EncodeToString(secret)}, "issuer": {"gymdeck"}}
	return (&url.URL{Scheme: "otpauth", Host: "totp", Path: "/gymdeck:" + user, RawQuery: q.Encode()}).String()
}
