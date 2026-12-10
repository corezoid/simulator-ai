package publicapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A confirm token ties graph_share_apply to a plan: an HMAC over the plan's fingerprint (root,
// grantee, privileges and the forecast) and an expiry. The apply recomputes the forecast and
// writes only when the token matches it, so a graph that changed in between sends the caller back
// to a fresh plan. Nothing is stored: the key is drawn at random per process, and a token is
// valid only in the process that issued it.

const shareTokenTTL = 10 * time.Minute

// shareNow is the clock; tests move it.
var shareNow = time.Now

var shareKey = sync.OnceValue(func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic("no entropy for the share token key: " + err.Error())
	}
	return key
})

func shareSign(fingerprint string, expires int64) string {
	mac := hmac.New(sha256.New, shareKey())
	mac.Write([]byte(strconv.FormatInt(expires, 10) + "|" + fingerprint))
	return hex.EncodeToString(mac.Sum(nil))
}

func issueShareToken(fingerprint string) string {
	expires := shareNow().Add(shareTokenTTL).Unix()
	return strconv.FormatInt(expires, 10) + "." + shareSign(fingerprint, expires)
}

// checkShareToken returns why the token does not authorise the forecast, or "".
func checkShareToken(token, fingerprint string) string {
	exp, mac, ok := strings.Cut(strings.TrimSpace(token), ".")
	expires, err := strconv.ParseInt(exp, 10, 64)
	switch {
	case strings.TrimSpace(token) == "":
		return "confirmToken required: call graph_share_plan with the same arguments first and show its forecast to the user"
	case !ok || err != nil:
		return "the confirmToken is not one this server issued"
	case shareNow().Unix() > expires:
		return "the confirmToken has expired (it is valid for 10 minutes)"
	case !hmac.Equal([]byte(mac), []byte(shareSign(fingerprint, expires))):
		return "the confirmToken does not match this share: the arguments differ from the plan, or the graph, its owners or the access on it changed since, so the forecast is no longer the one that was shown"
	}
	return ""
}
