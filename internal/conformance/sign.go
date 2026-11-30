package conformance

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"time"

	"github.com/orito-ai/orito-api/internal/model"
)

// Signing key names a case may use. The mock generates both at start, so no
// private key is ever committed. A JWKS response publishes only the first
// unless the case lists keys, which is how a case gets an unknown key ID.
const (
	KeyPublished = "test-1"
	KeyOther     = "test-2"
)

// keys holds the mock's signing keys.
type keys map[string]*rsa.PrivateKey

func newKeys() (keys, error) {
	k := keys{}
	for _, name := range []string{KeyPublished, KeyOther} {
		pk, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, err
		}
		k[name] = pk
	}
	return k, nil
}

// jwks is the JSON Web Key Set publishing the named keys.
func (k keys) jwks(names []string, c *model.Contract) map[string]any {
	if len(names) == 0 {
		names = []string{KeyPublished}
	}
	f := c.JWKS.Fields
	out := []any{}
	for _, name := range names {
		pk, ok := k[name]
		if !ok {
			continue
		}
		out = append(out, map[string]any{
			f.KeyType:     c.JWKS.KeyType,
			f.KeyID:       name,
			f.Use:         c.JWKS.Use,
			f.Algorithm:   c.UserInfo.AllowedAlgorithms[0],
			f.RSAModulus:  b64(pk.N.Bytes()),
			f.RSAExponent: b64(big.NewInt(int64(pk.E)).Bytes()),
		})
	}
	return map[string]any{f.Keys: out}
}

// signSpec is a case's `sign:` object.
type signSpec struct {
	Claims map[string]any `json:"claims"`
	Header map[string]any `json:"header"`
	// Key names the signing key; it defaults to KeyPublished.
	Key string `json:"key"`
	// Tamper flips a bit of the signature after signing.
	Tamper bool `json:"tamper"`
}

// relative matches a claim time relative to the case clock: "+5m", "-1h".
var relative = regexp.MustCompile(`^[+-][0-9]+(ms|s|m|h)$`)

// sign builds a compact RS256 JWS. Claims default iss and aud to the
// session's issuer and client ID; exp, iat and nbf may be relative to now.
func (k keys) sign(s signSpec, now time.Time, issuer, audience string, c *model.Contract) (string, error) {
	keyName := s.Key
	if keyName == "" {
		keyName = KeyPublished
	}
	pk, ok := k[keyName]
	if !ok {
		return "", fmt.Errorf("unknown signing key %q", keyName)
	}
	cl := c.UserInfo.Claims
	claims := map[string]any{cl.Issuer: issuer, cl.Audience: audience}
	for name, v := range s.Claims {
		claims[name] = v
	}
	for _, name := range []string{cl.Expiry, cl.IssuedAt, "nbf"} {
		if str, ok := claims[name].(string); ok && relative.MatchString(str) {
			d, err := time.ParseDuration(str)
			if err != nil {
				return "", err
			}
			claims[name] = now.Add(d).Unix()
		}
	}
	header := map[string]any{"alg": "RS256", "typ": c.UserInfo.Typ, "kid": keyName}
	for name, v := range s.Header {
		header[name] = v
	}

	h, err := canonicalJSON(header)
	if err != nil {
		return "", err
	}
	p, err := canonicalJSON(claims)
	if err != nil {
		return "", err
	}
	input := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, pk, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	if s.Tamper {
		sig[len(sig)-1] ^= 1
	}
	return input + "." + b64(sig), nil
}

// canonicalJSON marshals with sorted keys, so a token is the same bytes for
// the same claims.
func canonicalJSON(m map[string]any) ([]byte, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var buf []byte
	buf = append(buf, '{')
	for i, k := range keys {
		if i > 0 {
			buf = append(buf, ',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(m[k])
		if err != nil {
			return nil, err
		}
		buf = append(append(append(buf, kb...), ':'), vb...)
	}
	return append(buf, '}'), nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// resolveTokens replaces every {sign: ...} object inside v with a signed
// token.
func (k keys) resolveTokens(v any, now time.Time, issuer, audience string, c *model.Contract) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		if spec, ok := t["sign"]; ok && len(t) == 1 {
			var s signSpec
			b, err := json.Marshal(spec)
			if err != nil {
				return nil, err
			}
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, err
			}
			return k.sign(s, now, issuer, audience, c)
		}
		out := make(map[string]any, len(t))
		for name, x := range t {
			r, err := k.resolveTokens(x, now, issuer, audience, c)
			if err != nil {
				return nil, err
			}
			out[name] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			r, err := k.resolveTokens(x, now, issuer, audience, c)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	}
	return v, nil
}
