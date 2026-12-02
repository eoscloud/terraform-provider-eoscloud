package provider

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	eoscloud "go.eoscloud.io/go-eoscloud/eoscloud"
	"go.eoscloud.io/go-eoscloud/pkg/api"
	"go.eoscloud.io/go-eoscloud/pkg/auth"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
	"golang.org/x/oauth2"
)

// auth.NewTokenStore prefers the OS keyring over the supplied dir whenever
// the keyring is available (always, on macOS), so the dir alone gives no
// isolation. Each test uses a unique keyring service name and registers a
// DeleteAll cleanup so the developer's keyring is not polluted across runs.
var _ = Describe("loadDeviceFlowTokenSource", func() {
	ctx := context.Background()
	const authBaseURL = "https://auth.example.com"

	uniqueService := func() string {
		var b [8]byte
		_, err := rand.Read(b[:])
		Expect(err).NotTo(HaveOccurred())
		return "tf-provider-test-" + hex.EncodeToString(b[:])
	}

	type fixture struct {
		dir     string
		service string
	}

	newFixture := func() fixture {
		dir, err := os.MkdirTemp("", "tf-provider-auth-test-*")
		Expect(err).NotTo(HaveOccurred())
		service := uniqueService()
		DeferCleanup(func() {
			_ = auth.NewTokenStore(service, dir).DeleteAll()
			_ = os.RemoveAll(dir)
		})
		return fixture{dir: dir, service: service}
	}

	writeTokenUnderKey := func(f fixture, key string, tok oauth2.Token) {
		store := auth.NewTokenStore(f.service, f.dir)
		data, err := json.Marshal(tok)
		Expect(err).NotTo(HaveOccurred())
		Expect(store.Set(key, string(data))).To(Succeed())
	}

	// writeToken stores the token under the key `eosctl login` writes to.
	writeToken := func(f fixture, tok oauth2.Token) {
		writeTokenUnderKey(f, auth.DeviceFlowTokenKey(authBaseURL, auth.DefaultClientID), tok)
	}

	// jwtWithIssuer returns an unsigned JWT whose "iss" claim is issuer. A
	// token under the legacy key is only used when its issuer matches.
	jwtWithIssuer := func(issuer string) string {
		payload, err := json.Marshal(map[string]any{"iss": issuer})
		Expect(err).NotTo(HaveOccurred())
		enc := base64.RawURLEncoding
		return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(payload) + ".sig"
	}

	It("returns nil, nil when no cached token exists", func() {
		f := newFixture()
		ts, err := loadDeviceFlowTokenSource(ctx, f.service, f.dir, authBaseURL)
		Expect(err).NotTo(HaveOccurred())
		Expect(ts).To(BeNil())
	})

	It("returns a token source for a valid (non-expired) cached token", func() {
		f := newFixture()
		writeToken(f, oauth2.Token{
			AccessToken: "valid-access-token",
			TokenType:   "Bearer",
			Expiry:      time.Now().Add(1 * time.Hour),
		})

		ts, err := loadDeviceFlowTokenSource(ctx, f.service, filepath.Join(f.dir), authBaseURL)
		Expect(err).NotTo(HaveOccurred())
		Expect(ts).NotTo(BeNil())
	})

	It("returns an error for an expired token with no refresh token", func() {
		f := newFixture()
		writeToken(f, oauth2.Token{
			AccessToken:  "expired-access-token",
			TokenType:    "Bearer",
			Expiry:       time.Now().Add(-1 * time.Hour),
			RefreshToken: "",
		})

		ts, err := loadDeviceFlowTokenSource(ctx, f.service, f.dir, authBaseURL)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("eosctl login"))
		Expect(ts).To(BeNil())
	})

	It("returns a token source for an expired token that has a refresh token", func() {
		f := newFixture()
		writeToken(f, oauth2.Token{
			AccessToken:  "expired-access-token",
			TokenType:    "Bearer",
			Expiry:       time.Now().Add(-1 * time.Hour),
			RefreshToken: "valid-refresh-token",
		})

		ts, err := loadDeviceFlowTokenSource(ctx, f.service, f.dir, authBaseURL)
		Expect(err).NotTo(HaveOccurred())
		Expect(ts).NotTo(BeNil())
	})

	It("returns a token source for a token cached under the legacy key by the same auth server", func() {
		f := newFixture()
		writeTokenUnderKey(f, auth.DefaultDeviceFlowTokenKey, oauth2.Token{
			AccessToken: jwtWithIssuer(authBaseURL),
			TokenType:   "Bearer",
			Expiry:      time.Now().Add(1 * time.Hour),
		})

		ts, err := loadDeviceFlowTokenSource(ctx, f.service, f.dir, authBaseURL)
		Expect(err).NotTo(HaveOccurred())
		Expect(ts).NotTo(BeNil())
	})

	It("returns nil, nil when only another auth server's token is cached", func() {
		f := newFixture()
		const otherAuthBaseURL = "https://auth.other.example.com"
		tok := oauth2.Token{
			AccessToken: jwtWithIssuer(otherAuthBaseURL),
			TokenType:   "Bearer",
			Expiry:      time.Now().Add(1 * time.Hour),
		}
		writeTokenUnderKey(f, auth.DeviceFlowTokenKey(otherAuthBaseURL, auth.DefaultClientID), tok)
		writeTokenUnderKey(f, auth.DefaultDeviceFlowTokenKey, tok)

		ts, err := loadDeviceFlowTokenSource(ctx, f.service, f.dir, authBaseURL)
		Expect(err).NotTo(HaveOccurred())
		Expect(ts).To(BeNil())
	})
})

var _ = Describe("tokenSourceOptions", func() {
	// unsignedJWT returns an unsigned JWT carrying the given claims.
	unsignedJWT := func(claims map[string]any) string {
		payload, err := json.Marshal(claims)
		Expect(err).NotTo(HaveOccurred())
		enc := base64.RawURLEncoding
		return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(payload) + ".sig"
	}

	// listBuckets lists buckets through a client authenticated with token and
	// returns the request path and Authorization header the server saw.
	listBuckets := func(token string) (string, string, error) {
		var path, authz string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path, authz = r.URL.Path, r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":0,"results":[]}`))
		}))
		DeferCleanup(srv.Close)

		ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
		opts := append([]api.Option{api.WithBaseURL(srv.URL)}, tokenSourceOptions(context.Background(), ts)...)
		_, err := sdk.Wrap(eoscloud.NewClient(opts...)).OSBucket().List(context.Background(), nil)
		return path, authz, err
	}

	It("fills realm_id from a realm-scoped token", func() {
		token := unsignedJWT(map[string]any{"eos": map[string]any{"realm": "realm-123", "org": "org-1"}})

		path, authz, err := listBuckets(token)
		Expect(err).NotTo(HaveOccurred())
		Expect(path).To(Equal("/v1/realm-123/buckets/"))
		Expect(authz).To(Equal("Bearer " + token))
	})

	It("leaves realm_id unset rather than failing for a token without EOS claims", func() {
		_, authz, err := listBuckets("opaque-token")
		Expect(err).To(MatchError(ContainSubstring("realm_id")))
		Expect(authz).To(BeEmpty())
	})
})
