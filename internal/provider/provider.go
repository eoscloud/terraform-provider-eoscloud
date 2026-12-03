package provider

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	eoscloud "go.eoscloud.io/go-eoscloud/eoscloud"
	"go.eoscloud.io/go-eoscloud/pkg/api"
	"go.eoscloud.io/go-eoscloud/pkg/auth"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/paths"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
	"golang.org/x/oauth2"
)

var _ provider.Provider = &EoscloudProvider{}

type EoscloudProvider struct {
	version string
}

type EoscloudProviderModel struct {
	Token         types.String `tfsdk:"token"`
	Domain        types.String `tfsdk:"domain"`
	ClientID      types.String `tfsdk:"client_id"`
	ClientSecret  types.String `tfsdk:"client_secret"`
	TokenStoreDir types.String `tfsdk:"token_store_dir"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &EoscloudProvider{version: version}
	}
}

func (p *EoscloudProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "eoscloud"
	resp.Version = p.version
}

func (p *EoscloudProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Terraform provider for eos cloud.",
		Attributes: map[string]schema.Attribute{
			"token": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Bearer token for API authentication. Falls back to EOSCLOUD_TOKEN environment variable.",
			},
			"domain": schema.StringAttribute{
				Optional:    true,
				Validators:  []validator.String{domainValidator()},
				Description: "Domain name of the eos cloud instance (e.g. eoscloud.io). Falls back to EOS_BASE_DOMAIN environment variable. Defaults to eoscloud.io. Must be a bare hostname (no scheme, port or path). The token and client secret are sent to auth.<domain> and <service>.<domain>, so only use a domain you trust.",
			},
			"client_id": schema.StringAttribute{
				Optional:    true,
				Description: "OAuth2 client ID for client credentials flow. Falls back to EOS_CLIENT_ID environment variable.",
			},
			"client_secret": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "OAuth2 client secret for client credentials flow. Falls back to EOS_CLIENT_SECRET environment variable.",
			},
			"token_store_dir": schema.StringAttribute{
				Optional:    true,
				Description: "Directory where cached device-flow tokens are stored (written by `eosctl login` or eoscloud-mcp). Client-credentials tokens are kept in memory only. Falls back to EOS_TOKEN_STORE_DIR environment variable, then $XDG_CONFIG_HOME/eosctl/tokens (~/.config/eosctl/tokens when XDG_CONFIG_HOME is unset).",
			},
		},
	}
}

func (p *EoscloudProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config EoscloudProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The token store is shared with eosctl, which moved to the XDG base
	// directories. Migrate a store still sitting at a pre-XDG location so a
	// login cached by an older eosctl keeps working. Run unconditionally, as
	// eosctl does: whichever tool runs first wins, and the migration is a few
	// os.Lstat calls once there is nothing left to move.
	migrateLegacyPaths(ctx)

	tokenStoreDir, err := resolveTokenStoreDir(config.TokenStoreDir)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to determine token store directory",
			err.Error(),
		)
		return
	}

	settings := providerSettings{
		token:         attrOrEnv(config.Token, "EOSCLOUD_TOKEN"),
		clientID:      attrOrEnv(config.ClientID, "EOS_CLIENT_ID"),
		clientSecret:  attrOrEnv(config.ClientSecret, "EOS_CLIENT_SECRET"),
		domain:        resolveDomain(config.Domain),
		tokenStoreDir: tokenStoreDir,
	}

	// The schema validator covers the attribute; this also covers the
	// EOS_BASE_DOMAIN fallback. The domain is embedded in URLs that receive
	// credentials, so refuse anything but a bare hostname.
	if err := checkDomain(settings.domain); err != nil {
		resp.Diagnostics.AddError("Invalid domain", err.Error())
		return
	}

	authOpts, diags := authOptions(ctx, settings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	userAgentOpt, err := api.WithUserAgent("terraform-provider-eoscloud", p.version)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to set user agent",
			err.Error(),
		)
		return
	}

	opts := append([]api.Option{
		api.WithBaseURL("https://{service}." + settings.domain),
		userAgentOpt,
	}, authOpts...)
	sdkClient := sdk.Wrap(eoscloud.NewClient(opts...))
	resp.DataSourceData = sdkClient
	resp.ResourceData = sdkClient
}

// defaultDomain is used when neither the domain attribute nor EOS_BASE_DOMAIN
// says otherwise.
const defaultDomain = "eoscloud.io"

// providerSettings holds the provider configuration after every attribute has
// been resolved against its environment-variable fallback.
type providerSettings struct {
	token         string
	clientID      string
	clientSecret  string
	domain        string
	tokenStoreDir string
}

// attrOrEnv resolves an attribute against its environment fallback: a
// configured attribute wins, an unset one falls back to the environment, which
// yields "" when that is unset too.
func attrOrEnv(attr types.String, envVar string) string {
	if !attr.IsNull() && !attr.IsUnknown() {
		return attr.ValueString()
	}
	return os.Getenv(envVar)
}

func resolveDomain(attr types.String) string {
	if !attr.IsNull() && !attr.IsUnknown() {
		return attr.ValueString()
	}
	if v := os.Getenv("EOS_BASE_DOMAIN"); v != "" {
		return v
	}
	return defaultDomain
}

// resolveTokenStoreDir resolves the token store directory: attribute > env var
// > XDG default.
func resolveTokenStoreDir(attr types.String) (string, error) {
	if dir := attrOrEnv(attr, "EOS_TOKEN_STORE_DIR"); dir != "" {
		return dir, nil
	}
	return paths.TokenStoreDir()
}

// authOptions picks the authentication tier and returns the api.Options that
// apply it. Diagnostics are returned rather than written to the response so
// the caller keeps ownership of it.
func authOptions(ctx context.Context, settings providerSettings) ([]api.Option, diag.Diagnostics) {
	var diags diag.Diagnostics

	authBaseURL := "https://auth." + settings.domain

	// authCtx is detached from the Terraform Configure request ctx, which is
	// canceled as soon as Configure returns. The OAuth2 plumbing (token
	// refresh for static/device-flow tokens, client-credentials token fetch)
	// stores this ctx for the lifetime of the provider, so reusing the
	// Configure ctx would cause every subsequent API call to fail with
	// "context canceled" once it tried to talk to the token endpoint.
	authCtx := context.Background()

	switch {
	case settings.token != "":
		// Tier 1: static bearer token.
		tflog.Debug(ctx, "auth: using static bearer token")
		ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: settings.token})
		return tokenSourceOptions(authCtx, ts), diags

	case settings.clientID != "" && settings.clientSecret != "":
		// Tier 2: client credentials flow.
		tflog.Debug(ctx, "auth: using client credentials flow", map[string]any{"client_id": settings.clientID})
		// The SDK keeps client-credentials tokens in memory only; the keyring
		// service and token store dir are only used when the token store is
		// cleared, to remove tokens persisted by earlier versions.
		credentialFlowOptions := []auth.ClientCredentialsConfigOption{
			auth.WithClientCredentialsKeyringServiceName("terraform-provider-eoscloud"),
			auth.WithClientCredentialsAuthBaseURL(authBaseURL),
			auth.WithClientCredentialsFallbackTokenStoreDir(settings.tokenStoreDir),
			auth.WithAllowOrganizationScope(),
		}
		return []api.Option{api.WithClientCredentialsFlow(authCtx, settings.clientID, settings.clientSecret, credentialFlowOptions...)}, diags
	}

	// Tier 3: cached device-flow token (never trigger interactive flow).
	ts, err := loadDeviceFlowTokenSource(authCtx, deviceFlowKeyringService, settings.tokenStoreDir, authBaseURL)
	if err != nil {
		diags.AddError("Cached device-flow token error", err.Error())
		return nil, diags
	}
	if ts == nil {
		diags.AddError(
			"Missing authentication",
			"Set the token attribute or the EOSCLOUD_TOKEN environment variable, set client_id and client_secret for OAuth2 client credentials flow, or run `eosctl login` to cache a device-flow token.",
		)
		return nil, diags
	}

	tflog.Debug(ctx, "auth: using cached device-flow token", map[string]any{"token_store_dir": settings.tokenStoreDir})
	return tokenSourceOptions(authCtx, ts), diags
}

// tokenSourceOptions authenticates requests with ts and also hands the SDK a
// claims-aware view of it. The SDK fills the {realm_id} path parameter of
// realm-scoped endpoints from the token's eos.realm claim, but only reads the
// claims from a token source set via api.WithTokenSource; an HTTP client alone
// only attaches the bearer header, so those calls would fail with missing
// basePathPattern parameters.
func tokenSourceOptions(ctx context.Context, ts oauth2.TokenSource) []api.Option {
	return []api.Option{
		api.WithHTTPClient(oauth2.NewClient(ctx, ts)),
		api.WithTokenSource(claimsTokenSource{ts}),
	}
}

// claimsTokenSource adapts an oauth2.TokenSource to auth.TokenSourceWithClaims
// by reading the EOS claims from the current access token.
type claimsTokenSource struct {
	oauth2.TokenSource
}

// TokenClaims returns the realm and organization of the current token. A token
// without EOS claims (e.g. an opaque static token) yields empty claims, so the
// SDK leaves the path parameters untouched as it did before claims were read.
func (s claimsTokenSource) TokenClaims() (*auth.TokenClaims, error) {
	tok, err := s.Token()
	if err != nil {
		return nil, err
	}
	claims, err := auth.ExtractClaims(tok)
	if err != nil {
		return &auth.TokenClaims{}, nil //nolint:nilerr
	}
	return claims, nil
}

// ClearTokenStore is a no-op: the provider never owns the token store, the
// cached device-flow token belongs to eosctl.
func (claimsTokenSource) ClearTokenStore() error {
	return nil
}

// migrateLegacyPaths runs the pre-XDG path migration and forwards its notices
// to the Terraform log. The paths package writes to an io.Writer because eosctl
// sends those lines to stderr; a provider plugin's stderr is not shown to the
// user, so they are collected and re-emitted through tflog instead.
func migrateLegacyPaths(ctx context.Context) {
	var buf bytes.Buffer
	paths.MigrateLegacyPaths(&buf)

	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line != "" {
			tflog.Warn(ctx, line)
		}
	}
}

// deviceFlowKeyringService is the keyring service name under which the
// device-flow access token is stored by `eosctl login` and eoscloud-mcp.
// The provider reads from the same namespace so existing logins are reused.
const deviceFlowKeyringService = "eosctl-device-flow"

// loadDeviceFlowTokenSource loads the device-flow token that `eosctl login`
// cached for authBaseURL and returns an oauth2.TokenSource that can refresh it.
// The lookup is delegated to auth.LoadDeviceFlowToken so it always matches the
// key eosctl writes. It never triggers interactive device flow. Returns nil,
// nil when no cached token exists. Returns an error when the cached token is
// expired and has no refresh token (actionable error), or when the token
// cannot be parsed.
//
// keyringService is the service name passed to auth.NewTokenStore. Production
// callers pass deviceFlowKeyringService; tests pass a unique per-test value to
// isolate against the developer's real keyring (auth.NewTokenStore prefers the
// OS keyring over tokenStoreDir whenever the keyring is available — on macOS
// that's always — so the dir alone provides no test isolation).
func loadDeviceFlowTokenSource(ctx context.Context, keyringService, tokenStoreDir, authBaseURL string) (oauth2.TokenSource, error) {
	store := auth.NewTokenStore(keyringService, tokenStoreDir)
	cached, err := auth.LoadDeviceFlowToken(store, authBaseURL, auth.DefaultClientID)
	if err != nil {
		return nil, fmt.Errorf("failed to parse cached device-flow token: %w", err)
	}
	if cached == nil {
		// No cached token — signal "not found" with nil, nil.
		tflog.Debug(ctx, "auth: no cached device-flow token", map[string]any{
			"token_store_dir": tokenStoreDir,
			"token_key":       auth.DeviceFlowTokenKey(authBaseURL, auth.DefaultClientID),
		})
		return nil, nil //nolint:nilnil
	}
	tok := *cached

	// If the token is expired and has no refresh token, fail with an actionable error.
	if !tok.Valid() && tok.RefreshToken == "" {
		return nil, fmt.Errorf(
			"cached device-flow token is expired and has no refresh token; "+
				"re-run `eosctl login` or set client_id/client_secret in the provider configuration (expired at: %s)",
			tok.Expiry.Format(time.RFC3339),
		)
	}

	// Build an oauth2.Config so the token source can refresh if needed.
	conf := &oauth2.Config{
		ClientID: auth.DefaultClientID,
		Scopes:   []string{"openid", "offline"},
		Endpoint: oauth2.Endpoint{
			AuthURL:       fmt.Sprintf("%s/oauth2/auth", authBaseURL),
			DeviceAuthURL: fmt.Sprintf("%s/oauth2/device/auth", authBaseURL),
			TokenURL:      fmt.Sprintf("%s/oauth2/token", authBaseURL),
			AuthStyle:     oauth2.AuthStyleInParams,
		},
	}

	// ReuseTokenSource reuses the token as long as it's valid and refreshes via
	// the token endpoint when it expires. It will never prompt the user.
	return oauth2.ReuseTokenSource(&tok, conf.TokenSource(ctx, &tok)), nil
}

func (p *EoscloudProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewNetworkResource,
		NewACLResource,
		NewACLRuleResource,
		NewVMResource,
		NewVolumeResource,
		NewVolumeAttachmentResource,
		NewPublicIPResource,
		NewPublicIPAttachmentResource,
		NewPortForwardResource,
		NewSnapshotResource,
		NewTemplateResource,
		NewObjectStorageUserResource,
		NewObjectStorageBucketResource,
		NewRealmResource,
		NewMemberResource,
		NewClientCredentialResource,
		NewVMGroupResource,
		NewLoadBalancerResource,
		NewPeeringGroupResource,
	}
}

func (p *EoscloudProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewBlocksDataSource,
		NewBlockDataSource,
		NewDistrictsDataSource,
		NewDistrictDataSource,
		NewProductsDataSource,
		NewProductDataSource,
		NewVMProductsDataSource,
		NewVMProductDataSource,
		NewVolumeProductsDataSource,
		NewVolumeProductDataSource,
		NewPublicIPProductsDataSource,
		NewPublicIPProductDataSource,
		NewLoadBalancerProductsDataSource,
		NewLoadBalancerProductDataSource,
		NewVMImagesDataSource,
		NewVMImageDataSource,
		NewObjectStorageProductsDataSource,
		NewObjectStorageProductDataSource,
		NewObjectStorageBucketProductsDataSource,
		NewObjectStorageBucketProductDataSource,
		NewObjectStorageDistrictsDataSource,
		NewObjectStorageDistrictDataSource,
		NewMembersDataSource,
		NewNetworkPublicIPsDataSource,
	}
}
