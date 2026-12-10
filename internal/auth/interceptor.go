package auth

import (
	"context"
	"strings"

	"connectrpc.com/connect"

	"github.com/avrilogic/sendeplan/internal/store"
)

// Level is what a procedure needs.
type Level int

const (
	Public Level = iota // no session
	Viewer              // any signed-in user
	Admin
)

// Access is the level of each procedure. A procedure missing here is
// refused, so a new one cannot slip out unchecked.
var Access = map[string]Level{
	"/sendeplan.v1.AuthService/Login":          Public,
	"/sendeplan.v1.AuthService/WhoAmI":         Public, // answers unauthenticated itself
	"/sendeplan.v1.AuthService/Logout":         Viewer,
	"/sendeplan.v1.AuthService/ChangePassword": Viewer,

	"/sendeplan.v1.GuideService/ListChannels": Viewer,
	"/sendeplan.v1.GuideService/Now":          Viewer,
	"/sendeplan.v1.GuideService/Grid":         Viewer,
	"/sendeplan.v1.GuideService/ChannelGuide": Viewer,
	"/sendeplan.v1.GuideService/Search":       Viewer,
	"/sendeplan.v1.GuideService/GetProgramme": Viewer,

	"/sendeplan.v1.RecordingService/ListRecordings":  Viewer,
	"/sendeplan.v1.RecordingService/Record":          Admin,
	"/sendeplan.v1.RecordingService/RemoveRecording": Admin,
}

// adminServices need an admin for every procedure.
var adminServices = []string{
	"/sendeplan.v1.UserService/",
	"/sendeplan.v1.ChannelAdminService/",
	"/sendeplan.v1.SettingsService/",
	"/sendeplan.v1.SystemService/",
}

// LevelOf is the level a procedure needs; ok is false for an unknown one.
func LevelOf(procedure string) (Level, bool) {
	if l, ok := Access[procedure]; ok {
		return l, true
	}
	for _, p := range adminServices {
		if strings.HasPrefix(procedure, p) {
			return Admin, true
		}
	}
	return 0, false
}

// Interceptor enforces the levels on unary calls.
func Interceptor() connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if err := Check(ctx, req.Spec().Procedure); err != nil {
				return nil, err
			}
			return next(ctx, req)
		}
	}
}

// Check says whether the caller in ctx may call procedure.
func Check(ctx context.Context, procedure string) error {
	level, ok := LevelOf(procedure)
	if !ok {
		return connect.NewError(connect.CodePermissionDenied, nil)
	}
	if level == Public {
		return nil
	}
	c := CallerFrom(ctx)
	if c == nil {
		return connect.NewError(connect.CodeUnauthenticated, nil)
	}
	if level == Admin && c.User.Role != store.RoleAdmin {
		return connect.NewError(connect.CodePermissionDenied, nil)
	}
	return nil
}
