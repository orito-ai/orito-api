package model

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"time"
)

// Contract mirrors contract/contract.yaml. Decoding rejects unknown keys and
// validation rejects missing ones, so a key added to the file without a
// field here fails loudly instead of generating nothing.
type Contract struct {
	Version   int       `yaml:"version"`
	Endpoints Endpoints `yaml:"endpoints"`
	Transport Transport `yaml:"transport"`
	Headers   Headers   `yaml:"headers"`
	Retry     Retry     `yaml:"retry"`
	Token     Token     `yaml:"token"`
	JWKS      JWKS      `yaml:"jwks"`
	UserInfo  UserInfo  `yaml:"userinfo"`
	Env       Env       `yaml:"env"`
	Subjects  Subjects  `yaml:"subjects"`
	Directory Directory `yaml:"directory"`
	Errors    Errors    `yaml:"errors"`
}

// Millis is a duration written as integer milliseconds.
type Millis int64

// Duration converts m to a time.Duration.
func (m Millis) Duration() time.Duration { return time.Duration(m) * time.Millisecond }

type Endpoints struct {
	Production struct {
		BaseURL  string `yaml:"base_url"`
		TokenURL string `yaml:"token_url"`
		// PreviousTokenURLs are earlier production token URLs, still carried
		// by credentials issued before TokenURL moved.
		PreviousTokenURLs []string `yaml:"previous_token_urls" contract:"may_be_empty"`
		UserInfoIssuer    string   `yaml:"userinfo_issuer"`
	} `yaml:"production"`
	UserInfoJWKSPath string `yaml:"userinfo_jwks_path"`
}

type Transport struct {
	ConnectProtocolVersion string `yaml:"connect_protocol_version"`
	ContentType            string `yaml:"content_type"`
	UserAgentPrefix        string `yaml:"user_agent_prefix"`
	DefaultTimeout         Millis `yaml:"default_timeout_ms"`
	MaxErrorBodyBytes      int64  `yaml:"max_error_body_bytes"`
}

type Headers struct {
	Accept                 string `yaml:"accept"`
	Authorization          string `yaml:"authorization"`
	ContentType            string `yaml:"content_type"`
	UserAgent              string `yaml:"user_agent"`
	ConnectProtocolVersion string `yaml:"connect_protocol_version"`
	ConnectTimeoutMs       string `yaml:"connect_timeout_ms"`
	ErrorID                string `yaml:"error_id"`
	ErrorReason            string `yaml:"error_reason"`
	RateLimitLimit         string `yaml:"rate_limit_limit"`
	RateLimitRemaining     string `yaml:"rate_limit_remaining"`
	RateLimitReset         string `yaml:"rate_limit_reset"`
	RetryAfter             string `yaml:"retry_after"`
	MCPTunnelSecret        string `yaml:"mcp_tunnel_secret"`
	MCPTunnelSecretLegacy  string `yaml:"mcp_tunnel_secret_legacy"`
}

type Retry struct {
	RetryableCodes []string `yaml:"retryable_codes"`
	MaxAttempts    int      `yaml:"max_attempts"`
	InitialBackoff Millis   `yaml:"initial_backoff_ms"`
	MaxBackoff     Millis   `yaml:"max_backoff_ms"`
	Multiplier     float64  `yaml:"multiplier"`
	Jitter         string   `yaml:"jitter"`
}

type Token struct {
	GrantType       string  `yaml:"grant_type"`
	ClientAuth      string  `yaml:"client_auth"`
	RenewFraction   float64 `yaml:"renew_fraction"`
	MinRenewLead    Millis  `yaml:"min_renew_lead_ms"`
	MintTimeout     Millis  `yaml:"mint_timeout_ms"`
	MaxBodyBytes    int64   `yaml:"max_body_bytes"`
	DefaultLifetime Millis  `yaml:"default_lifetime_ms"`
	Request         struct {
		ContentType    string `yaml:"content_type"`
		GrantTypeParam string `yaml:"grant_type_param"`
		ScopeParam     string `yaml:"scope_param"`
		ScopeSeparator string `yaml:"scope_separator"`
	} `yaml:"request"`
	Response struct {
		AccessToken      string `yaml:"access_token"`
		ExpiresIn        string `yaml:"expires_in"`
		Error            string `yaml:"error"`
		ErrorDescription string `yaml:"error_description"`
	} `yaml:"response"`
	AuthScheme         string            `yaml:"auth_scheme"`
	OAuthErrors        map[string]string `yaml:"oauth_errors"`
	OAuthErrorByStatus map[string]string `yaml:"oauth_error_by_status"`
	OAuthErrorOther5xx string            `yaml:"oauth_error_other_5xx"`
	OAuthErrorOther    string            `yaml:"oauth_error_other"`
}

type JWKS struct {
	TTL          Millis `yaml:"ttl_ms"`
	FetchTimeout Millis `yaml:"fetch_timeout_ms"`
	MinRefetch   Millis `yaml:"min_refetch_ms"`
	MaxBodyBytes int64  `yaml:"max_body_bytes"`
	Fields       struct {
		Keys        string `yaml:"keys"`
		KeyType     string `yaml:"key_type"`
		KeyID       string `yaml:"key_id"`
		Use         string `yaml:"use"`
		Algorithm   string `yaml:"algorithm"`
		RSAModulus  string `yaml:"rsa_modulus"`
		RSAExponent string `yaml:"rsa_exponent"`
	} `yaml:"fields"`
	KeyType string `yaml:"key_type"`
	Use     string `yaml:"use"`
}

type UserInfo struct {
	MetaKey           string   `yaml:"meta_key"`
	Typ               string   `yaml:"typ"`
	AllowedAlgorithms []string `yaml:"allowed_algorithms"`
	ClockSkew         Millis   `yaml:"clock_skew_ms"`
	Claims            struct {
		Issuer            string `yaml:"issuer"`
		Subject           string `yaml:"subject"`
		Audience          string `yaml:"audience"`
		Expiry            string `yaml:"expiry"`
		IssuedAt          string `yaml:"issued_at"`
		Name              string `yaml:"name"`
		PreferredUsername string `yaml:"preferred_username"`
		Email             string `yaml:"email"`
		CustomAttributes  string `yaml:"custom_attributes"`
	} `yaml:"claims"`
}

type Env struct {
	ClientID        string `yaml:"client_id"`
	ClientSecret    string `yaml:"client_secret"`
	TokenURL        string `yaml:"token_url"`
	BaseURL         string `yaml:"base_url"`
	TenantID        string `yaml:"tenant_id"`
	Issuer          string `yaml:"issuer"`
	JWKSURL         string `yaml:"jwks_url"`
	Scopes          string `yaml:"scopes"`
	MCPSharedSecret string `yaml:"mcp_shared_secret"`
}

type Subjects struct {
	TenantSeparator string `yaml:"tenant_separator"`
	Prefixes        struct {
		User       string `yaml:"user"`
		Bot        string `yaml:"bot"`
		AICoworker string `yaml:"ai_coworker"`
		App        string `yaml:"app"`
	} `yaml:"prefixes"`
}

type Directory struct {
	DefaultPageSize      int `yaml:"default_page_size"`
	MaxPageSize          int `yaml:"max_page_size"`
	MaxConcurrentLookups int `yaml:"max_concurrent_lookups"`
}

type Errors struct {
	WireCodes        []string          `yaml:"wire_codes"`
	SDKCodes         []string          `yaml:"sdk_codes"`
	WireToSDK        map[string]string `yaml:"wire_to_sdk"`
	WireToSDKOther   string            `yaml:"wire_to_sdk_other"`
	HTTPStatusToWire map[string]string `yaml:"http_status_to_wire"`
	HTTPStatusOther  string            `yaml:"http_status_other"`
	// Empty while the SDKs raise no reason of their own.
	SDKReasons map[string]string `yaml:"sdk_reasons" contract:"may_be_empty"`
	// The reasons the server may send, each with the wire code it comes with.
	ServerReasons map[string]string `yaml:"server_reasons"`
}

// Pair is one entry of a contract map.
type Pair struct{ Key, Value string }

// Sorted returns m's entries sorted by key, so output never depends on map
// order.
func Sorted(m map[string]string) []Pair {
	out := make([]Pair, 0, len(m))
	for k, v := range m {
		out = append(out, Pair{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// StatusPair is one entry of a map keyed by HTTP status.
type StatusPair struct {
	Status int
	Value  string
}

// SortedStatus returns m's entries sorted by status. Keys are validated to be
// three-digit statuses.
func SortedStatus(m map[string]string) []StatusPair {
	out := make([]StatusPair, 0, len(m))
	for k, v := range m {
		n, _ := strconv.Atoi(k)
		out = append(out, StatusPair{n, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Status < out[j].Status })
	return out
}

// validate checks what the YAML decoder can't: that nothing is missing, and
// that every code the contract refers to is one it defines.
func (c *Contract) validate() error {
	if c.Version != 1 {
		return fmt.Errorf("contract: version %d, want 1", c.Version)
	}
	if path := firstZero(reflect.ValueOf(*c), "contract"); path != "" {
		return fmt.Errorf("%s: missing or empty", path)
	}
	if c.Retry.Jitter != "full" {
		return fmt.Errorf("contract: retry.jitter %q: only \"full\" is implemented", c.Retry.Jitter)
	}
	if c.Directory.DefaultPageSize > c.Directory.MaxPageSize {
		return fmt.Errorf("contract: directory.default_page_size exceeds max_page_size")
	}

	wire := setOf(c.Errors.WireCodes)
	sdk := setOf(c.Errors.SDKCodes)
	refs := []struct {
		where string
		codes []string
		in    map[string]bool
		set   string
	}{
		{"retry.retryable_codes", c.Retry.RetryableCodes, wire, "wire_codes"},
		{"errors.wire_to_sdk keys", keys(c.Errors.WireToSDK), wire, "wire_codes"},
		{"errors.wire_to_sdk values", values(c.Errors.WireToSDK), sdk, "sdk_codes"},
		{"errors.wire_to_sdk_other", []string{c.Errors.WireToSDKOther}, sdk, "sdk_codes"},
		{"errors.http_status_to_wire", values(c.Errors.HTTPStatusToWire), wire, "wire_codes"},
		{"errors.http_status_other", []string{c.Errors.HTTPStatusOther}, wire, "wire_codes"},
		{"errors.server_reasons", values(c.Errors.ServerReasons), wire, "wire_codes"},
		{"token.oauth_errors", values(c.Token.OAuthErrors), wire, "wire_codes"},
		{"token.oauth_error_by_status", values(c.Token.OAuthErrorByStatus), wire, "wire_codes"},
		{"token.oauth_error_other_5xx", []string{c.Token.OAuthErrorOther5xx}, wire, "wire_codes"},
		{"token.oauth_error_other", []string{c.Token.OAuthErrorOther}, wire, "wire_codes"},
	}
	for _, r := range refs {
		for _, code := range r.codes {
			if !r.in[code] {
				return fmt.Errorf("contract: %s: %q is not in errors.%s", r.where, code, r.set)
			}
		}
	}
	for _, m := range []struct {
		where string
		m     map[string]string
	}{{"errors.http_status_to_wire", c.Errors.HTTPStatusToWire}, {"token.oauth_error_by_status", c.Token.OAuthErrorByStatus}} {
		for k := range m.m {
			if n, err := strconv.Atoi(k); err != nil || n < 100 || n > 599 {
				return fmt.Errorf("contract: %s: %q is not an HTTP status", m.where, k)
			}
		}
	}
	return nil
}

// firstZero returns the path of the first zero-valued field under v, or "".
// Every key in the contract is required, so zero means missing; only a list or
// map tagged contract:"may_be_empty" may be empty.
func firstZero(v reflect.Value, path string) string {
	switch v.Kind() {
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			if f.Tag.Get("contract") == "may_be_empty" && v.Field(i).Len() == 0 {
				continue
			}
			name := f.Tag.Get("yaml")
			if p := firstZero(v.Field(i), path+"."+name); p != "" {
				return p
			}
		}
		return ""
	case reflect.Slice, reflect.Map:
		if v.Len() == 0 {
			return path
		}
		return ""
	default:
		if v.IsZero() {
			return path
		}
		return ""
	}
}

func setOf(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func values(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
