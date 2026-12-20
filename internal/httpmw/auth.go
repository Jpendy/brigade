package httpmw

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/Jpendy/brigade/internal/auth"
	authv1 "github.com/Jpendy/brigade/internal/gen/brigade/auth/v1"
)

// apiPackages is the prefix of every proto package that holds our API.
const apiPackages = "brigade."

// AccessPolicy holds the auth decision of every API method, by the method's URL path, such as
// "/brigade.orders.v1.OrderService/GetOrder".
type AccessPolicy map[string]access

// access is who may call one method: anyone, or a caller with one of the roles.
type access struct {
	noLogin bool
	roles   []auth.Role
}

// NewAccessPolicy reads each API method's auth decision, the (brigade.auth.v1.access) option beside it in the .proto
// file (ADR-0011), from files. Its error names every method without a valid one.
func NewAccessPolicy(files *protoregistry.Files) (AccessPolicy, error) {
	policy := AccessPolicy{}
	var errs []error
	files.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(file.Package()), apiPackages) {
			return true
		}
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				method := service.Methods().Get(j)
				decision, err := methodAccess(method)
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", method.FullName(), err))
					continue
				}
				policy[fmt.Sprintf("/%s/%s", service.FullName(), method.Name())] = decision
			}
		}
		return true
	})
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("API methods without a valid auth decision (ADR-0011):\n%w", err)
	}
	return policy, nil
}

// methodAccess returns method's auth decision.
func methodAccess(method protoreflect.MethodDescriptor) (access, error) {
	opt, _ := proto.GetExtension(method.Options(), authv1.E_Access).(*authv1.Access)
	if opt.GetNoLogin() == (len(opt.GetRoles()) > 0) { // both or neither
		return access{}, errors.New("set the (brigade.auth.v1.access) option to either no_login or roles")
	}
	decision := access{noLogin: opt.GetNoLogin()}
	for _, protoRole := range opt.GetRoles() {
		role, err := toRole(protoRole)
		if err != nil {
			return access{}, err
		}
		decision.roles = append(decision.roles, role)
	}
	return decision, nil
}

// toRole converts the proto option's role to the one tokens are checked against.
func toRole(role authv1.Role) (auth.Role, error) {
	switch role {
	case authv1.Role_ROLE_CUSTOMER:
		return auth.RoleCustomer, nil
	case authv1.Role_ROLE_RESTAURANT:
		return auth.RoleRestaurant, nil
	case authv1.Role_ROLE_COURIER:
		return auth.RoleCourier, nil
	default:
		return "", fmt.Errorf("role %v has no auth.Role", role)
	}
}

// Auth lets a request through to next, the API's routes, if the policy allows its caller, whom handlers then find with
// auth.CallerFrom. It answers a refused caller before reading the body, in the protocol they called with. It is
// middleware, not a Connect interceptor, so main applies it once and no domain's Register can leave it out (ADR-0011).
func Auth(policy AccessPolicy, verifier *auth.Verifier, next http.Handler) http.Handler {
	errs := connect.NewErrorWriter()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path
		decision, ok := policy[method]
		if !ok {
			http.NotFound(w, r)
			return
		}
		r.Pattern = method // the access log's route

		ctx := r.Context()
		if !decision.noLogin {
			caller, err := authorize(decision, verifier, r)
			if err != nil {
				if connect.CodeOf(err) == connect.CodeUnauthenticated {
					// HTTP requires it on a 401. Not error metadata: gRPC sends that as a trailer, where HTTP forbids it.
					w.Header().Set("WWW-Authenticate", "Bearer")
				}
				if err := errs.Write(w, r, err); err != nil {
					slog.WarnContext(ctx, "write auth error", "err", err)
				}
				return
			}
			ctx = auth.WithCaller(ctx, caller)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// authorize returns the request's caller if their token is valid and has one of decision's roles, or the Connect error to
// answer with.
func authorize(decision access, verifier *auth.Verifier, r *http.Request) (auth.Caller, error) {
	ctx := r.Context()
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return auth.Caller{}, connect.NewError(connect.CodeUnauthenticated, errors.New("an access token is required"))
	}
	caller, err := verifier.Verify(ctx, token)
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return auth.Caller{}, connect.NewError(connect.CodeCanceled, errors.New("request canceled"))
	case errors.Is(err, auth.ErrKeysUnavailable):
		slog.ErrorContext(ctx, "can't verify access tokens", "err", err)
		return auth.Caller{}, connect.NewError(connect.CodeUnavailable, errors.New("can't check access tokens now, try again later"))
	default:
		slog.DebugContext(ctx, "access token refused", "err", err)
		return auth.Caller{}, connect.NewError(connect.CodeUnauthenticated, errors.New("invalid access token"))
	}
	if !slices.ContainsFunc(decision.roles, caller.HasRole) {
		return auth.Caller{}, connect.NewError(connect.CodePermissionDenied, errors.New("your role can't call this method"))
	}
	return caller, nil
}
