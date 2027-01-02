package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/tests/testutil"
)

func createUserHTTP(t *testing.T, s *stack, token, email string, roles ...string) *platformv1.User {
	t.Helper()
	var resp platformv1.CreateUserResponse
	r := s.do(http.MethodPost, "/users", token, map[string]any{
		"email":     email,
		"full_name": "Nama Lengkap",
		"roles":     roles,
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &resp)
	if resp.User == nil || resp.User.Id == "" {
		t.Fatalf("create user returned empty response: %s", r.body)
	}
	return resp.User
}

func TestUsersHTTPCRUDAndPagination(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)

	// Wire format keeps snake_case proto field names.
	create := s.do(http.MethodPost, "/users", token, map[string]any{
		"email":     "  Admin@Example.COM ",
		"full_name": "  Budi Santoso ",
		"phone":     "081200000001",
		"photo_url": "https://cdn.example/budi.png",
		"roles":     []string{"Admin", "admin", "IT"},
	})
	s.requireStatus(create, http.StatusCreated)
	wire := create.asMap(t)
	userMap, ok := wire["user"].(map[string]any)
	if !ok {
		t.Fatalf("response missing user object: %s", create.body)
	}
	if userMap["email"] != "admin@example.com" || userMap["full_name"] != "Budi Santoso" {
		t.Fatalf("unexpected user wire fields: %s", create.body)
	}
	if _, hasSnake := userMap["is_active"]; !hasSnake {
		t.Fatalf("expected is_active snake_case field: %s", create.body)
	}
	if _, hasCamel := userMap["isActive"]; hasCamel {
		t.Fatalf("unexpected camelCase field in response: %s", create.body)
	}

	var created platformv1.CreateUserResponse
	create.decode(t, &created)
	user := created.User
	if len(user.Roles) != 2 || user.Roles[0] != "admin" || user.Roles[1] != "it" {
		t.Fatalf("normalized roles = %v", user.Roles)
	}
	if !user.IsActive {
		t.Fatalf("new user should be active")
	}
	if user.CreatedAt == nil || user.UpdatedAt == nil || user.CreatedAt.AsTime().IsZero() {
		t.Fatalf("missing timestamps: %s", create.body)
	}

	// Duplicate email (case-insensitive) -> 409.
	dup := s.do(http.MethodPost, "/users", token, map[string]any{
		"email": "ADMIN@example.com", "full_name": "Duplicate",
	})
	s.requireError(dup, http.StatusConflict, "CONFLICT")

	// Validation errors.
	badEmail := s.do(http.MethodPost, "/users", token, map[string]any{
		"email": "not-an-email", "full_name": "X",
	})
	s.requireError(badEmail, http.StatusBadRequest, "VALIDATION_FAILED")
	blankName := s.do(http.MethodPost, "/users", token, map[string]any{
		"email": "b@example.com", "full_name": "   ",
	})
	s.requireError(blankName, http.StatusBadRequest, "VALIDATION_FAILED")

	second := createUserHTTP(t, s, token, "second@example.com", "operator")

	// Get by id.
	var got platformv1.GetUserResponse
	r := s.do(http.MethodGet, "/users/"+user.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &got)
	if got.User.Id != user.Id || got.User.Email != "admin@example.com" {
		t.Fatalf("GetUser = %+v", got.User)
	}

	s.requireError(s.do(http.MethodGet, "/users/not-a-uuid", token, nil), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodGet, "/users/11111111-1111-4111-8111-111111111111", token, nil), http.StatusNotFound, "NOT_FOUND")

	// List + search + pagination.
	var all platformv1.ListUsersResponse
	r = s.do(http.MethodGet, "/users?page=1&page_size=1", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &all)
	if all.Total != 2 || len(all.Items) != 1 || all.Page != 1 || all.PageSize != 1 {
		t.Fatalf("ListUsers page = %+v", &all)
	}

	var searched platformv1.ListUsersResponse
	r = s.do(http.MethodGet, "/users?search=second", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &searched)
	if searched.Total != 1 || len(searched.Items) != 1 || searched.Items[0].Id != second.Id {
		t.Fatalf("ListUsers search = %+v", &searched)
	}

	tooLongSearch := s.do(http.MethodGet, "/users?search="+strings.Repeat("x", 101), token, nil)
	s.requireError(tooLongSearch, http.StatusBadRequest, "VALIDATION_FAILED")

	// Update.
	var updated platformv1.UpdateUserResponse
	r = s.do(http.MethodPut, "/users/"+user.Id, token, map[string]any{
		"email":     "Admin.New@Example.com",
		"full_name": "Budi Baru",
		"phone":     "08129999",
		"photo_url": "https://cdn.example/new.png",
		"roles":     []string{"Owner"},
		"is_active": false,
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &updated)
	if updated.User.Email != "admin.new@example.com" || updated.User.FullName != "Budi Baru" ||
		updated.User.IsActive || len(updated.User.Roles) != 1 || updated.User.Roles[0] != "owner" {
		t.Fatalf("updated user = %+v", updated.User)
	}

	conflict := s.do(http.MethodPut, "/users/"+user.Id, token, map[string]any{
		"email": "second@example.com", "full_name": "Conflict", "is_active": true,
	})
	s.requireError(conflict, http.StatusConflict, "CONFLICT")

	// Delete.
	var deleted platformv1.DeleteUserResponse
	r = s.do(http.MethodDelete, "/users/"+user.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &deleted)
	if deleted.Id != user.Id {
		t.Fatalf("delete response id = %q", deleted.Id)
	}
	s.requireError(s.do(http.MethodGet, "/users/"+user.Id, token, nil), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodDelete, "/users/"+user.Id, token, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestUsersGRPC(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)

	var created platformv1.CreateUserResponse
	if err := s.grpcCall(token, grpcMethod("UserService", "CreateUser"),
		&platformv1.CreateUserRequest{
			Email:    "grpc@example.com",
			FullName: "GRPC User",
			Roles:    []string{"admin"},
		}, &created); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	id := created.User.Id

	var got platformv1.GetUserResponse
	if err := s.grpcCall(token, grpcMethod("UserService", "GetUser"),
		&platformv1.GetUserRequest{Id: id}, &got); err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if got.User.Email != "grpc@example.com" {
		t.Fatalf("GetUser = %+v", got.User)
	}

	var list platformv1.ListUsersResponse
	if err := s.grpcCall(token, grpcMethod("UserService", "ListUsers"),
		&platformv1.ListUsersRequest{Search: "grpc", Page: 1, PageSize: 5}, &list); err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("ListUsers = %+v", &list)
	}

	var updated platformv1.UpdateUserResponse
	if err := s.grpcCall(token, grpcMethod("UserService", "UpdateUser"),
		&platformv1.UpdateUserRequest{
			Id:       id,
			Email:    "grpc2@example.com",
			FullName: "GRPC Updated",
			Roles:    []string{"it"},
			IsActive: true,
		}, &updated); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if updated.User.FullName != "GRPC Updated" || updated.User.Roles[0] != "it" {
		t.Fatalf("UpdateUser = %+v", updated.User)
	}

	dupErr := s.grpcCall(token, grpcMethod("UserService", "CreateUser"),
		&platformv1.CreateUserRequest{Email: "grpc2@example.com", FullName: "Dup"},
		&platformv1.CreateUserResponse{})
	s.requireGRPCCode(dupErr, codes.AlreadyExists)

	notFoundErr := s.grpcCall(token, grpcMethod("UserService", "GetUser"),
		&platformv1.GetUserRequest{Id: "11111111-1111-4111-8111-111111111111"},
		&platformv1.GetUserResponse{})
	s.requireGRPCCode(notFoundErr, codes.NotFound)

	invalidErr := s.grpcCall(token, grpcMethod("UserService", "CreateUser"),
		&platformv1.CreateUserRequest{Email: "bad", FullName: "X"},
		&platformv1.CreateUserResponse{})
	s.requireGRPCCode(invalidErr, codes.InvalidArgument)

	var deleted platformv1.DeleteUserResponse
	if err := s.grpcCall(token, grpcMethod("UserService", "DeleteUser"),
		&platformv1.DeleteUserRequest{Id: id}, &deleted); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if deleted.Id != id {
		t.Fatalf("deleted id = %q", deleted.Id)
	}
}

func TestProfileHTTPAndGRPC(t *testing.T) {
	s := newStack(t)
	operator := testutil.AccessToken(operatorID)
	user := createUserHTTP(t, s, operator, "profile@example.com", "staff")
	userToken := testutil.AccessToken(user.Id)

	// Initial /me has no linked staff/student/parent.
	var me platformv1.GetMeResponse
	r := s.do(http.MethodGet, "/me", userToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &me)
	if me.Profile == nil || me.Profile.User == nil || me.Profile.User.Id != user.Id {
		t.Fatalf("GetMe = %s", r.body)
	}
	if me.Profile.Staff != nil || me.Profile.Student != nil || me.Profile.Parent != nil {
		t.Fatalf("unexpected linked profiles: %s", r.body)
	}

	// PATCH updates only provided fields.
	var patched platformv1.UpdateProfileResponse
	r = s.do(http.MethodPatch, "/me", userToken, map[string]any{
		"full_name": "Nama Diperbarui",
		"phone":     "08121111",
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &patched)
	if patched.Profile.User.FullName != "Nama Diperbarui" || patched.Profile.User.Phone != "08121111" {
		t.Fatalf("PATCH /me = %+v", patched.Profile.User)
	}

	// PUT with only phone keeps full_name/photo_url unchanged.
	var put platformv1.UpdateProfileResponse
	r = s.do(http.MethodPut, "/me", userToken, map[string]any{
		"phone": "08122222",
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &put)
	if put.Profile.User.FullName != "Nama Diperbarui" || put.Profile.User.Phone != "08122222" ||
		put.Profile.User.PhotoUrl != "" || put.Profile.User.Email != "profile@example.com" {
		t.Fatalf("PUT /me partial = %+v", put.Profile.User)
	}

	// Alias routes.
	var alias platformv1.GetMeResponse
	r = s.do(http.MethodGet, "/profile/me", userToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &alias)
	if alias.Profile.User.Phone != "08122222" {
		t.Fatalf("/profile/me = %+v", alias.Profile.User)
	}

	// Validation failures.
	s.requireError(s.do(http.MethodPatch, "/me", userToken, map[string]any{
		"full_name": strings.Repeat("x", 256),
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPatch, "/me", userToken, map[string]any{
		"phone": strings.Repeat("1", 31),
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	// Unknown user from a valid token -> 404.
	ghostToken := testutil.AccessToken("11111111-1111-4111-8111-111111111111")
	s.requireError(s.do(http.MethodGet, "/me", ghostToken, nil), http.StatusNotFound, "NOT_FOUND")

	// Link 1:1 relations and verify /me aggregates them.
	var staffResp platformv1.CreateStaffResponse
	r = s.do(http.MethodPost, "/staff", operator, map[string]any{
		"user_id": user.Id, "nip": "19800101", "position": "Guru",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &staffResp)
	var studentResp platformv1.CreateStudentResponse
	r = s.do(http.MethodPost, "/students", operator, map[string]any{
		"user_id": user.Id, "nis": "1001",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &studentResp)
	var parentResp platformv1.CreateParentResponse
	r = s.do(http.MethodPost, "/parents", operator, map[string]any{
		"user_id": user.Id, "relationship": "mother",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &parentResp)

	var aggregated platformv1.GetMeResponse
	r = s.do(http.MethodGet, "/me", userToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &aggregated)
	if aggregated.Profile.Staff == nil || aggregated.Profile.Student == nil || aggregated.Profile.Parent == nil {
		t.Fatalf("aggregated /me missing relations: %s", r.body)
	}
	if aggregated.Profile.Staff.Id != staffResp.Staff.Id ||
		aggregated.Profile.Student.Id != studentResp.Student.Id ||
		aggregated.Profile.Parent.Id != parentResp.Parent.Id {
		t.Fatalf("aggregated /me relation mismatch: %s", r.body)
	}

	// gRPC profile: update + get.
	var grpcUpdated platformv1.UpdateProfileResponse
	if err := s.grpcCall(userToken, grpcMethod("ProfileService", "UpdateProfile"),
		&platformv1.UpdateProfileRequest{FullName: "Nama GRPC", PhotoUrl: "https://cdn.example/p.png"},
		&grpcUpdated); err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if grpcUpdated.Profile.User.FullName != "Nama GRPC" ||
		grpcUpdated.Profile.User.PhotoUrl != "https://cdn.example/p.png" ||
		grpcUpdated.Profile.User.Phone != "08122222" {
		t.Fatalf("gRPC update profile = %+v", grpcUpdated.Profile.User)
	}
	if grpcUpdated.Profile.Staff == nil || grpcUpdated.Profile.Student == nil || grpcUpdated.Profile.Parent == nil {
		t.Fatalf("gRPC profile missing relations: %+v", grpcUpdated.Profile)
	}

	var grpcMe platformv1.GetMeResponse
	if err := s.grpcCall(userToken, grpcMethod("ProfileService", "GetMe"),
		&platformv1.GetMeRequest{}, &grpcMe); err != nil {
		t.Fatalf("GetMe gRPC: %v", err)
	}
	if grpcMe.Profile.User.FullName != "Nama GRPC" || grpcMe.Profile.Staff == nil {
		t.Fatalf("gRPC GetMe = %+v", grpcMe.Profile)
	}

	ghostErr := s.grpcCall(ghostToken, grpcMethod("ProfileService", "GetMe"),
		&platformv1.GetMeRequest{}, &platformv1.GetMeResponse{})
	s.requireGRPCCode(ghostErr, codes.NotFound)
}
