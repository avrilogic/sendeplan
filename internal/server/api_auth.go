package server

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/avrilogic/sendeplan/gen/sendeplan/v1"
	"github.com/avrilogic/sendeplan/internal/auth"
	"github.com/avrilogic/sendeplan/internal/store"
)

func userProto(u store.User) *v1.User {
	out := &v1.User{Name: u.Name, Role: v1.Role(u.Role), Created: ts(u.Created)}
	if !u.LastLogin.IsZero() {
		out.LastLogin = ts(u.LastLogin)
	}
	return out
}

func ts(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func (s *Server) features(ctx context.Context) *v1.Features {
	st, _ := s.Store.Settings(ctx)
	return &v1.Features{
		Watch:      s.Live.Available() && st.LiveMax > 0,
		Recordings: s.Link.On(ctx),
		Version:    s.Version,
	}
}

func (s *Server) Login(ctx context.Context, req *connect.Request[v1.LoginRequest]) (*connect.Response[v1.LoginResponse], error) {
	u, cookie, err := s.Auth.Login(ctx, req.Msg.Name, req.Msg.Password)
	switch {
	case errors.Is(err, auth.ErrBadLogin):
		return nil, connect.NewError(connect.CodeUnauthenticated, err)
	case errors.Is(err, auth.ErrTooMany):
		return nil, connect.NewError(connect.CodeResourceExhausted, err)
	case err != nil:
		return nil, internal(err)
	}
	s.Log.Info("sign-in", "user", u.Name, "from", auth.RequestFrom(ctx).RemoteIP)
	res := connect.NewResponse(&v1.LoginResponse{User: userProto(u)})
	res.Header().Add("Set-Cookie", cookie.String())
	return res, nil
}

func (s *Server) Logout(ctx context.Context, _ *connect.Request[v1.LogoutRequest]) (*connect.Response[v1.LogoutResponse], error) {
	res := connect.NewResponse(&v1.LogoutResponse{})
	res.Header().Add("Set-Cookie", s.Auth.Logout(ctx).String())
	return res, nil
}

func (s *Server) WhoAmI(ctx context.Context, _ *connect.Request[v1.WhoAmIRequest]) (*connect.Response[v1.WhoAmIResponse], error) {
	c := auth.CallerFrom(ctx)
	if c == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, nil)
	}
	u := userProto(c.User)
	u.Guest = c.Guest
	return connect.NewResponse(&v1.WhoAmIResponse{User: u, Features: s.features(ctx)}), nil
}

func (s *Server) ChangePassword(ctx context.Context, req *connect.Request[v1.ChangePasswordRequest]) (*connect.Response[v1.ChangePasswordResponse], error) {
	c := auth.CallerFrom(ctx)
	if c.Guest {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("sign in first"))
	}
	if !auth.VerifyPassword(c.User.PasswordHash, req.Msg.CurrentPassword) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("the current password is wrong"))
	}
	if err := auth.CheckPassword(req.Msg.NewPassword); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	hash, err := auth.HashPassword(req.Msg.NewPassword)
	if err != nil {
		return nil, internal(err)
	}
	if err := s.Store.UpdateUser(ctx, c.User.Name, 0, hash); err != nil {
		return nil, internal(err)
	}
	// UpdateUser ended every session, this one too: start a new one.
	_, cookie, err := s.Auth.Login(ctx, c.User.Name, req.Msg.NewPassword)
	if err != nil {
		return nil, internal(err)
	}
	res := connect.NewResponse(&v1.ChangePasswordResponse{})
	res.Header().Add("Set-Cookie", cookie.String())
	return res, nil
}

var userName = regexp.MustCompile(`^[\p{L}\p{N}._@-]{1,64}$`)

func (s *Server) ListUsers(ctx context.Context, _ *connect.Request[v1.ListUsersRequest]) (*connect.Response[v1.ListUsersResponse], error) {
	users, err := s.Store.Users(ctx)
	if err != nil {
		return nil, internal(err)
	}
	out := &v1.ListUsersResponse{}
	for _, u := range users {
		out.Users = append(out.Users, userProto(u))
	}
	return connect.NewResponse(out), nil
}

func validRole(r v1.Role) bool { return r == v1.Role_ROLE_VIEWER || r == v1.Role_ROLE_ADMIN }

func (s *Server) CreateUser(ctx context.Context, req *connect.Request[v1.CreateUserRequest]) (*connect.Response[v1.CreateUserResponse], error) {
	m := req.Msg
	name := strings.TrimSpace(m.Name)
	if !userName.MatchString(name) {
		return nil, invalid("a name of letters, digits and . _ @ -, at most 64")
	}
	if !validRole(m.Role) {
		return nil, invalid("choose a role")
	}
	if err := auth.CheckPassword(m.Password); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	hash, err := auth.HashPassword(m.Password)
	if err != nil {
		return nil, internal(err)
	}
	u := store.User{Name: name, PasswordHash: hash, Role: int(m.Role), Created: time.Now().UTC()}
	if err := s.Store.CreateUser(ctx, u); errors.Is(err, store.ErrExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, errors.New("a user of that name exists"))
	} else if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&v1.CreateUserResponse{User: userProto(u)}), nil
}

func (s *Server) UpdateUser(ctx context.Context, req *connect.Request[v1.UpdateUserRequest]) (*connect.Response[v1.UpdateUserResponse], error) {
	m := req.Msg
	if m.Role != v1.Role_ROLE_UNSPECIFIED && !validRole(m.Role) {
		return nil, invalid("unknown role")
	}
	hash := ""
	if m.Password != "" {
		if err := auth.CheckPassword(m.Password); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
		var err error
		if hash, err = auth.HashPassword(m.Password); err != nil {
			return nil, internal(err)
		}
	}
	err := s.Store.UpdateUser(ctx, m.Name, int(m.Role), hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, notFound("no such user")
	case errors.Is(err, store.ErrLastAdmin):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, internal(err)
	}
	u, err := s.Store.User(ctx, m.Name)
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&v1.UpdateUserResponse{User: userProto(u)}), nil
}

func (s *Server) DeleteUser(ctx context.Context, req *connect.Request[v1.DeleteUserRequest]) (*connect.Response[v1.DeleteUserResponse], error) {
	if c := auth.CallerFrom(ctx); c != nil && c.User.Name == req.Msg.Name {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("you cannot delete yourself"))
	}
	err := s.Store.DeleteUser(ctx, req.Msg.Name)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, notFound("no such user")
	case errors.Is(err, store.ErrLastAdmin):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, internal(err)
	}
	return connect.NewResponse(&v1.DeleteUserResponse{}), nil
}
