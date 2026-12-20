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
func policyFor(t *testing.T, a *authv1.Access) (httpmw.AccessPolicy, error) {
	t.Helper()
	opts := &descriptorpb.MethodOptions{}
	if a != nil {
		proto.SetExtension(opts, authv1.E_Access, a)
	}
	f, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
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
	if err := files.RegisterFile(f); err != nil {
		t.Fatal(err)
	}
	return httpmw.NewAccessPolicy(files)
}

func TestAccessPolicyRejects(t *testing.T) {
	customer := []authv1.Role{authv1.Role_ROLE_CUSTOMER}
	for name, a := range map[string]*authv1.Access{
		"no decision":           nil,
		"an empty decision":     {},
		"both":                  {NoLogin: true, Roles: customer},
		"the unspecified role":  {Roles: []authv1.Role{authv1.Role_ROLE_UNSPECIFIED}},
		"a role with no Go one": {Roles: []authv1.Role{99}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := policyFor(t, a); err == nil || !strings.Contains(err.Error(), "brigade.test.v1.S.M") {
				t.Errorf("err = %v, want one that names the method", err)
			}
		})
	}
}

func TestAuth(t *testing.T) {
	kc := authtest.Start(t)
	down := httptest.NewServer(nil)
	down.Close()

	only := func(r authv1.Role) *authv1.Access { return &authv1.Access{Roles: []authv1.Role{r}} }
	roles := &authv1.Access{Roles: []authv1.Role{authv1.Role_ROLE_RESTAURANT, authv1.Role_ROLE_COURIER}}
	token := func(role string) string {
		return "Bearer " + kc.Token(t, map[string]any{"roles": []string{role}})
	}
	tests := []struct {
		name          string
		access        *authv1.Access
		keys, authz   string
		want          int
		wantReachedBy string // the caller's ID, or "nobody" for a method that needs no login
	}{
		{"customer", only(authv1.Role_ROLE_CUSTOMER), kc.URL, token("customer"), 200, authtest.Subject},
		{"restaurant", only(authv1.Role_ROLE_RESTAURANT), kc.URL, token("restaurant"), 200, authtest.Subject},
		{"courier", only(authv1.Role_ROLE_COURIER), kc.URL, token("courier"), 200, authtest.Subject},
		{"lowercase scheme", roles, kc.URL, strings.Replace(token("courier"), "Bearer", "bearer", 1), 200, authtest.Subject},
		{"none of the roles", roles, kc.URL, token("customer"), 403, ""},
		{"no header", roles, kc.URL, "", 401, ""},
		{"another scheme", roles, kc.URL, "Basic abc", 401, ""},
		{"bad token", roles, kc.URL, "Bearer nonsense", 401, ""},
		{"keys unavailable", roles, down.URL, token("courier"), 503, ""},
		{"no login", &authv1.Access{NoLogin: true}, down.URL, "", 200, "nobody"},
		{"no login ignores a bad token", &authv1.Access{NoLogin: true}, down.URL, "Bearer nonsense", 200, "nobody"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy, err := policyFor(t, tt.access)
			if err != nil {
				t.Fatal(err)
			}
			reachedBy := ""
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				reachedBy = "nobody"
				if c, err := auth.CallerFrom(r.Context()); err == nil {
					reachedBy = c.ID.String()
				}
			})
			verifier := auth.NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, tt.keys)

			req := httptest.NewRequest(http.MethodPost, "/brigade.test.v1.S/M", nil)
			req.Header.Set("Content-Type", "application/json")
			if tt.authz != "" {
				req.Header.Set("Authorization", tt.authz)
			}
			rec := httptest.NewRecorder()
			httpmw.Auth(policy, verifier, next).ServeHTTP(rec, req)

			if rec.Code != tt.want || reachedBy != tt.wantReachedBy {
				t.Errorf("status %d, reached by %q; want %d, %q", rec.Code, reachedBy, tt.want, tt.wantReachedBy)
			}
			if got := rec.Header().Get("WWW-Authenticate"); (got == "Bearer") != (tt.want == 401) {
				t.Errorf("WWW-Authenticate = %q with status %d", got, rec.Code)
			}
		})
	}
}
