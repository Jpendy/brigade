package httpmw_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/Jpendy/brigade/internal/auth"
	"github.com/Jpendy/brigade/internal/auth/authtest"
	authv1 "github.com/Jpendy/brigade/internal/gen/brigade/auth/v1"
	"github.com/Jpendy/brigade/internal/httpmw"
)

// policyFor returns the policy of a service brigade.test.v1.S with one method, M, that has the given auth decision.
func policyFor(t *testing.T, access *authv1.Access) (httpmw.AccessPolicy, error) {
	t.Helper()
	opts := &descriptorpb.MethodOptions{}
	if access != nil {
		proto.SetExtension(opts, authv1.E_Access, access)
	}
	fileDescriptor, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("test.proto"), Package: proto.String("brigade.test.v1"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("E")}},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("S"), Method: []*descriptorpb.MethodDescriptorProto{{
			Name: proto.String("M"), InputType: proto.String(".brigade.test.v1.E"), OutputType: proto.String(".brigade.test.v1.E"), Options: opts,
		}}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := new(protoregistry.Files)
	if err := files.RegisterFile(fileDescriptor); err != nil {
		t.Fatal(err)
	}
	return httpmw.NewAccessPolicy(files)
}

func TestAccessPolicyRejects(t *testing.T) {
	customer := []authv1.Role{authv1.Role_ROLE_CUSTOMER}
	for name, access := range map[string]*authv1.Access{
		"no decision":           nil,
		"an empty decision":     {},
		"both":                  {NoLogin: true, Roles: customer},
		"the unspecified role":  {Roles: []authv1.Role{authv1.Role_ROLE_UNSPECIFIED}},
		"a role with no Go one": {Roles: []authv1.Role{99}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := policyFor(t, access); err == nil || !strings.Contains(err.Error(), "brigade.test.v1.S.M") {
				t.Errorf("err = %v, want one that names the method", err)
			}
		})
	}
}

func TestAuth(t *testing.T) {
	keycloak := authtest.Start(t)
	down := httptest.NewServer(nil)
	down.Close()

	only := func(role authv1.Role) *authv1.Access { return &authv1.Access{Roles: []authv1.Role{role}} }
	roles := &authv1.Access{Roles: []authv1.Role{authv1.Role_ROLE_RESTAURANT, authv1.Role_ROLE_COURIER}}
	token := func(role string) string {
		return "Bearer " + keycloak.Token(t, map[string]any{"roles": []string{role}})
	}
	tests := []struct {
		name          string
		access        *authv1.Access
		keys, authz   string
		want          int
		wantReachedBy string // the caller's ID, or "nobody" for a method that needs no login
	}{
		{"customer", only(authv1.Role_ROLE_CUSTOMER), keycloak.URL, token("customer"), 200, authtest.Subject},
		{"restaurant", only(authv1.Role_ROLE_RESTAURANT), keycloak.URL, token("restaurant"), 200, authtest.Subject},
		{"courier", only(authv1.Role_ROLE_COURIER), keycloak.URL, token("courier"), 200, authtest.Subject},
		{"lowercase scheme", roles, keycloak.URL, strings.Replace(token("courier"), "Bearer", "bearer", 1), 200, authtest.Subject},
		{"none of the roles", roles, keycloak.URL, token("customer"), 403, ""},
		{"no header", roles, keycloak.URL, "", 401, ""},
		{"another scheme", roles, keycloak.URL, "Basic abc", 401, ""},
		{"bad token", roles, keycloak.URL, "Bearer nonsense", 401, ""},
		{"keys unavailable", roles, down.URL, token("courier"), 503, ""},
		{"no login", &authv1.Access{NoLogin: true}, down.URL, "", 200, "nobody"},
		{"no login ignores a bad token", &authv1.Access{NoLogin: true}, down.URL, "Bearer nonsense", 200, "nobody"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			policy, err := policyFor(t, testCase.access)
			if err != nil {
				t.Fatal(err)
			}
			reachedBy := ""
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				reachedBy = "nobody"
				if caller, err := auth.CallerFrom(r.Context()); err == nil {
					reachedBy = caller.ID.String()
				}
			})
			verifier := auth.NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, testCase.keys)

			req := httptest.NewRequest(http.MethodPost, "/brigade.test.v1.S/M", nil)
			req.Header.Set("Content-Type", "application/json")
			if testCase.authz != "" {
				req.Header.Set("Authorization", testCase.authz)
			}
			rec := httptest.NewRecorder()
			httpmw.Auth(policy, verifier, next).ServeHTTP(rec, req)

			if rec.Code != testCase.want || reachedBy != testCase.wantReachedBy {
				t.Errorf("status %d, reached by %q; want %d, %q", rec.Code, reachedBy, testCase.want, testCase.wantReachedBy)
			}
			if got := rec.Header().Get("WWW-Authenticate"); (got == "Bearer") != (testCase.want == 401) {
				t.Errorf("WWW-Authenticate = %q with status %d", got, rec.Code)
			}
		})
	}
}
