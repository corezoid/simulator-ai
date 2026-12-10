package publicapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// A confirm token ties graph_share_apply to a plan: an HMAC over the plan's fingerprint (root,
// grantee, privileges and the forecast) and an expiry. The apply recomputes the forecast and
// writes only when the token matches it, so a graph that changed in between sends the caller back
// to a fresh plan. Nothing is stored.
//
// The key is derived from the credential the plan was read with, the API origin and the
// workspace, so a token holds in another process of the same host and session: the AI Console
// relay starts a fresh process for every tool call. It never leaves the process, and a model,
// which never sees the credential, cannot compute a token. A login whose token was renewed in
// between, or another person's credential, gets a fresh plan instead.

const shareTokenTTL = 10 * time.Minute

// shareNow is the clock; tests move it.
var shareNow = time.Now

// shareKey is the token key of this client's credential.
func (c *Client) shareKey(ctx context.Context) ([]byte, error) {
	credential, err := c.authorization(ctx)
	if err != nil {
		return nil, err
	}
	if credential == "" {
		return nil, errors.New("no credential to bind a confirm token to")
	}
	key := sha256.Sum256([]byte("simulator-ai graph share token v1\x00" + credential + "\x00" + c.config.Origin + "\x00" + c.workspace()))
	return key[:], nil
}

func shareSign(key []byte, fingerprint string, expires int64) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(strconv.FormatInt(expires, 10) + "|" + fingerprint))
	return hex.EncodeToString(mac.Sum(nil))
}

func issueShareToken(key []byte, fingerprint string) string {
	expires := shareNow().Add(shareTokenTTL).Unix()
	return strconv.FormatInt(expires, 10) + "." + shareSign(key, fingerprint, expires)
}

// checkShareToken returns why the token does not authorise the forecast, or "".
func checkShareToken(key []byte, token, fingerprint string) string {
	exp, mac, ok := strings.Cut(strings.TrimSpace(token), ".")
	expires, err := strconv.ParseInt(exp, 10, 64)
	switch {
	case strings.TrimSpace(token) == "":
		return "confirmToken required: call graph_share_plan with the same arguments first and show its forecast to the user"
	case !ok || err != nil:
		return "the confirmToken is not one this server issued"
	case shareNow().Unix() > expires:
		return "the confirmToken has expired (it is valid for 10 minutes)"
	case !hmac.Equal([]byte(mac), []byte(shareSign(key, fingerprint, expires))):
		return "the confirmToken does not match this share: the arguments differ from the plan, the graph, its owners or the access on it changed since, or it was issued for another credential, so the forecast is no longer the one that was shown"
	}
	return ""
}
