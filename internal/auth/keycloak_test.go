package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const demoPassword = "brigade-local-demo"

// startKeycloak runs Keycloak with the repo's realm and returns its base URL.
func startKeycloak(t *testing.T) string {
	t.Helper()
	image := os.Getenv("KEYCLOAK_IMAGE")
	if image == "" {
		t.Fatal("KEYCLOAK_IMAGE is not set: run the tests with `task test`")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	ctr, err := testcontainers.Run(ctx, image,
		testcontainers.WithCmd("start-dev", "--import-realm"),
		testcontainers.WithEnv(map[string]string{"KC_BOOTSTRAP_ADMIN_USERNAME": "admin", "KC_BOOTSTRAP_ADMIN_PASSWORD": "admin"}),
		testcontainers.WithExposedPorts("8080/tcp"),
		testcontainers.WithFiles(testcontainers.ContainerFile{
			HostFilePath:      "../../keycloak/brigade-realm.json",
			ContainerFilePath: "/opt/keycloak/data/import/brigade-realm.json",
			FileMode:          0o644,
		}),
		testcontainers.WithWaitStrategyAndDeadline(2*time.Minute, wait.ForHTTP("/realms/brigade").WithPort("8080/tcp")),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start keycloak: %v", err)
	}
	base, err := ctr.PortEndpoint(ctx, "8080/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	return base
}

// requestToken calls the realm's token endpoint and returns the answer's status and body.
func requestToken(t *testing.T, issuer string, form url.Values) (int, map[string]any) {
	t.Helper()
	resp, err := http.PostForm(issuer+"/protocol/openid-connect/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

// passwordLogin logs a demo user in with a password through client.
func passwordLogin(t *testing.T, issuer string, client string, user string) (int, map[string]any) {
	t.Helper()
	return requestToken(t, issuer, url.Values{
		"grant_type": {"password"}, "scope": {"openid"}, "client_id": {client},
		"username": {user + "@brigade.example"}, "password": {demoPassword},
	})
}

// brigadeRoles returns the caller's Brigade roles, leaving out any of Keycloak's own.
func brigadeRoles(caller Caller) []Role {
	var ours []Role
	for _, role := range []Role{RoleCustomer, RoleRestaurant, RoleCourier} {
		if caller.HasRole(role) {
			ours = append(ours, role)
		}
	}
	return ours
}

const webRedirect = "http://localhost:3000/cb"

// webClient is a browser of sorts: it keeps cookies, and stops at redirects so a test can read them.
func webClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// signUp creates a user as the web app will: the sign-up page through brigade-web, then the authorization code flow with
// PKCE. It returns the access token.
func signUp(t *testing.T, issuer string, email string) string {
	t.Helper()
	browser := webClient(t)
	pkceVerifier := rand.Text() + rand.Text()
	hash := sha256.Sum256([]byte(pkceVerifier))
	resp, err := browser.Get(issuer + "/protocol/openid-connect/registrations?" + url.Values{
		"client_id": {"brigade-web"}, "redirect_uri": {webRedirect}, "response_type": {"code"}, "scope": {"openid"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "code_challenge_method": {"S256"},
	}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	page, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	action := regexp.MustCompile(`action="([^"]+)"`).FindSubmatch(page)
	if action == nil {
		t.Fatalf("no sign-up form: %s\n%s", resp.Status, page)
	}

	form, err := browser.PostForm(html.UnescapeString(string(action[1])), url.Values{
		"email": {email}, "firstName": {"New"}, "lastName": {"User"},
		"password": {demoPassword}, "password-confirm": {demoPassword},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = form.Body.Close() }()
	back, err := form.Location()
	if err != nil || !strings.HasPrefix(back.String(), webRedirect) {
		t.Fatalf("sign-up answered %s, redirect %v (err: %v), want a redirect to the app", form.Status, back, err)
	}

	status, body := requestToken(t, issuer, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"brigade-web"}, "redirect_uri": {webRedirect},
		"code": {back.Query().Get("code")}, "code_verifier": {pkceVerifier},
	})
	if status != http.StatusOK {
		t.Fatalf("exchange code: %d %v", status, body)
	}
	access, _ := body["access_token"].(string)
	return access
}

// checkAccessToken checks what ADR-0010 §2 says about an access token: it lasts 5 minutes, because it can't be revoked,
// and it doesn't carry the user's name or email.
func checkAccessToken(t *testing.T, token string) {
	t.Helper()
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	var times jwt.Claims
	var claims map[string]any
	if err := parsed.UnsafeClaimsWithoutVerification(&times, &claims); err != nil {
		t.Fatal(err)
	}
	// Not the response's expires_in: that is the time left when Keycloak answers, so it can be a second short.
	if got := times.Expiry.Time().Sub(times.IssuedAt.Time()); got != 5*time.Minute {
		t.Errorf("the access token lasts %s, want 5m", got)
	}
	for _, name := range []string{"name", "given_name", "family_name", "email", "preferred_username"} {
		if _, ok := claims[name]; ok {
			t.Errorf("the access token carries %s", name)
		}
	}
}

// TestRealm checks the realm file against a real Keycloak: its tokens carry what Verify reads, and it keeps ADR-0010's
// login rules.
func TestRealm(t *testing.T) {
	issuer := startKeycloak(t) + "/realms/brigade"
	verifier := NewVerifier(t.Context(), issuer, "brigade-api", issuer+"/protocol/openid-connect/certs")

	for user, want := range map[string]struct {
		id   string
		role Role
	}{
		"customer":   {"01938a10-0000-7000-8000-000000001001", RoleCustomer},
		"restaurant": {"01938a10-0000-7000-8000-000000001002", RoleRestaurant},
		"courier":    {"01938a10-0000-7000-8000-000000001003", RoleCourier},
	} {
		t.Run(user, func(t *testing.T) {
			status, body := passwordLogin(t, issuer, "brigade-local", user)
			if status != http.StatusOK {
				t.Fatalf("login: %d %v", status, body)
			}
			access, _ := body["access_token"].(string)
			checkAccessToken(t, access)
			caller, err := verifier.Verify(t.Context(), access)
			if err != nil {
				t.Fatal(err)
			}
			if caller.ID.String() != want.id {
				t.Errorf("ID = %s, want %s", caller.ID, want.id)
			}
			if got := brigadeRoles(caller); !slices.Equal(got, []Role{want.role}) {
				t.Errorf("roles = %v, want only %s", got, want.role)
			}

			idToken, _ := body["id_token"].(string)
			if _, err := verifier.Verify(t.Context(), idToken); err == nil || !strings.Contains(err.Error(), "audience") {
				t.Errorf("an ID token used as an access token: err = %v, want an audience error", err)
			}
		})
	}

	t.Run("sign-up through the web client", func(t *testing.T) {
		access := signUp(t, issuer, "new@brigade.example")
		checkAccessToken(t, access)
		caller, err := verifier.Verify(t.Context(), access)
		if err != nil {
			t.Fatal(err)
		}
		if got := brigadeRoles(caller); !slices.Equal(got, []Role{RoleCustomer}) {
			t.Errorf("roles = %v, want only customer", got)
		}
	})

	t.Run("the web client refuses password login", func(t *testing.T) {
		if status, body := passwordLogin(t, issuer, "brigade-web", "customer"); status == http.StatusOK || body["error"] != "unauthorized_client" {
			t.Errorf("got %d %v, want unauthorized_client", status, body["error"])
		}
	})

	// These requests ask brigade-web for a login page, and Keycloak refuses them with a redirect that names the error.
	for name, testCase := range map[string]struct {
		params url.Values
		want   string
	}{
		"the web client requires PKCE": {url.Values{"scope": {"openid"}}, "invalid_request"},
		// Keycloak's profile and email scopes would put the name and email in the access token (ADR-0010 §2). One request
		// each, because Keycloak refuses a request if any one of its scopes isn't allowed.
		"the web client can't ask for the name": {url.Values{
			"scope": {"openid profile"}, "code_challenge": {strings.Repeat("a", 43)}, "code_challenge_method": {"S256"},
		}, "invalid_scope"},
		"the web client can't ask for the email": {url.Values{
			"scope": {"openid email"}, "code_challenge": {strings.Repeat("a", 43)}, "code_challenge_method": {"S256"},
		}, "invalid_scope"},
	} {
		t.Run(name, func(t *testing.T) {
			params := url.Values{"client_id": {"brigade-web"}, "redirect_uri": {webRedirect}, "response_type": {"code"}}
			maps.Copy(params, testCase.params)
			resp, err := webClient(t).Get(issuer + "/protocol/openid-connect/auth?" + params.Encode())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if loc := resp.Header.Get("Location"); !strings.Contains(loc, "error="+testCase.want) {
				t.Errorf("got %s, Location %q, want error=%s", resp.Status, loc, testCase.want)
			}
		})
	}
}
