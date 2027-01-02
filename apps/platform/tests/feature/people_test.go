package feature_test

import (
	"net/http"
	"testing"

	"google.golang.org/grpc/codes"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/tests/testutil"
)

func TestStaffHTTPAndGRPC(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)
	user1 := createUserHTTP(t, s, token, "staff1@example.com", "staff")
	user2 := createUserHTTP(t, s, token, "staff2@example.com", "staff")

	// Validation and reference errors.
	s.requireError(s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id": "not-a-uuid",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id": "11111111-1111-4111-8111-111111111111",
	}), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id": user1.Id, "joined_at": "02-01-2026",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id": user1.Id, "employment_status": "retired",
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	// Create.
	var created platformv1.CreateStaffResponse
	r := s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id":           user1.Id,
		"nip":               "198001012005011001",
		"position":          "Guru Matematika",
		"department":        "Akademik",
		"phone":             "08121111",
		"address":           "Jl. Merdeka No. 1",
		"employment_status": "active",
		"joined_at":         "2026-01-02",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &created)
	staff := created.Staff
	if staff.UserId != user1.Id || staff.Nip != "198001012005011001" || !staff.IsActive {
		t.Fatalf("created staff = %+v", staff)
	}

	// 1:1 user constraint and unique NIP.
	s.requireError(s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id": user1.Id, "nip": "other",
	}), http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/staff", token, map[string]any{
		"user_id": user2.Id, "nip": "198001012005011001",
	}), http.StatusConflict, "CONFLICT")

	// Get and by-user.
	var got platformv1.GetStaffResponse
	r = s.do(http.MethodGet, "/staff/"+staff.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &got)
	if got.Staff.Id != staff.Id {
		t.Fatalf("GetStaff = %+v", got.Staff)
	}

	var byUser platformv1.GetStaffByUserResponse
	r = s.do(http.MethodGet, "/staff/by-user/"+user1.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &byUser)
	if byUser.Staff.Id != staff.Id {
		t.Fatalf("GetStaffByUser = %+v", byUser.Staff)
	}
	s.requireError(s.do(http.MethodGet, "/staff/by-user/"+user2.Id, token, nil), http.StatusNotFound, "NOT_FOUND")

	// List + search.
	var list platformv1.ListStaffResponse
	r = s.do(http.MethodGet, "/staff?search=Matematika&page=1&page_size=10", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != staff.Id {
		t.Fatalf("ListStaff = %+v", &list)
	}

	// Update.
	var updated platformv1.UpdateStaffResponse
	r = s.do(http.MethodPut, "/staff/"+staff.Id, token, map[string]any{
		"nip":               "198001012005011001",
		"position":          "Kepala Sekolah",
		"department":        "Pimpinan",
		"employment_status": "on_leave",
		"joined_at":         "2026-01-02",
		"is_active":         false,
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &updated)
	if updated.Staff.Position != "Kepala Sekolah" || updated.Staff.EmploymentStatus != "on_leave" || updated.Staff.IsActive {
		t.Fatalf("updated staff = %+v", updated.Staff)
	}

	// Delete.
	var deleted platformv1.DeleteStaffResponse
	r = s.do(http.MethodDelete, "/staff/"+staff.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &deleted)
	if deleted.Id != staff.Id {
		t.Fatalf("delete id = %q", deleted.Id)
	}
	s.requireError(s.do(http.MethodGet, "/staff/"+staff.Id, token, nil), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodDelete, "/staff/"+staff.Id, token, nil), http.StatusNotFound, "NOT_FOUND")

	// gRPC coverage.
	grpcUser := createUserHTTP(t, s, token, "staff-grpc@example.com", "staff")
	var gCreated platformv1.CreateStaffResponse
	if err := s.grpcCall(token, grpcMethod("StaffService", "CreateStaff"),
		&platformv1.CreateStaffRequest{
			UserId: grpcUser.Id, Nip: "GRPC-NIP", Position: "Staf TU", JoinedAt: "2026-02-01",
		}, &gCreated); err != nil {
		t.Fatalf("CreateStaff gRPC: %v", err)
	}
	if gCreated.Staff.EmploymentStatus != "active" {
		t.Fatalf("default employment_status = %q", gCreated.Staff.EmploymentStatus)
	}
	gID := gCreated.Staff.Id

	var gGot platformv1.GetStaffResponse
	if err := s.grpcCall(token, grpcMethod("StaffService", "GetStaff"),
		&platformv1.GetStaffRequest{Id: gID}, &gGot); err != nil {
		t.Fatalf("GetStaff gRPC: %v", err)
	}
	var gByUser platformv1.GetStaffByUserResponse
	if err := s.grpcCall(token, grpcMethod("StaffService", "GetStaffByUser"),
		&platformv1.GetStaffByUserRequest{UserId: grpcUser.Id}, &gByUser); err != nil {
		t.Fatalf("GetStaffByUser gRPC: %v", err)
	}
	if gByUser.Staff.Id != gID {
		t.Fatalf("GetStaffByUser gRPC = %+v", gByUser.Staff)
	}
	var gList platformv1.ListStaffResponse
	if err := s.grpcCall(token, grpcMethod("StaffService", "ListStaff"),
		&platformv1.ListStaffRequest{Search: "Staf", Page: 1, PageSize: 5}, &gList); err != nil {
		t.Fatalf("ListStaff gRPC: %v", err)
	}
	if gList.Total != 1 {
		t.Fatalf("ListStaff gRPC = %+v", &gList)
	}
	var gUpdated platformv1.UpdateStaffResponse
	if err := s.grpcCall(token, grpcMethod("StaffService", "UpdateStaff"),
		&platformv1.UpdateStaffRequest{
			Id: gID, Position: "Kepala TU", EmploymentStatus: "active", IsActive: true,
		}, &gUpdated); err != nil {
		t.Fatalf("UpdateStaff gRPC: %v", err)
	}
	if gUpdated.Staff.Position != "Kepala TU" {
		t.Fatalf("UpdateStaff gRPC = %+v", gUpdated.Staff)
	}
	dupErr := s.grpcCall(token, grpcMethod("StaffService", "CreateStaff"),
		&platformv1.CreateStaffRequest{UserId: grpcUser.Id},
		&platformv1.CreateStaffResponse{})
	s.requireGRPCCode(dupErr, codes.AlreadyExists)
	if err := s.grpcCall(token, grpcMethod("StaffService", "DeleteStaff"),
		&platformv1.DeleteStaffRequest{Id: gID}, &platformv1.DeleteStaffResponse{}); err != nil {
		t.Fatalf("DeleteStaff gRPC: %v", err)
	}
}

func TestStudentsHTTPAndGRPC(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)
	user1 := createUserHTTP(t, s, token, "student1@example.com", "student")
	user2 := createUserHTTP(t, s, token, "student2@example.com", "student")

	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user1.Id,
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user1.Id, "nis": "1001", "gender": "X",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user1.Id, "nis": "1001", "birth_date": "2010-13-01",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user1.Id, "nis": "1001", "entry_year": "26",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": "11111111-1111-4111-8111-111111111111", "nis": "1001",
	}), http.StatusNotFound, "NOT_FOUND")

	var created platformv1.CreateStudentResponse
	r := s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id":        user1.Id,
		"nis":            "20260001",
		"nisn":           "0011223344",
		"gender":         "l",
		"birth_date":     "2010-05-12",
		"birth_place":    "Bandung",
		"address":        "Jl. Sudirman",
		"religion":       "Islam",
		"entry_year":     "2026",
		"preferred_name": "Ana",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &created)
	student := created.Student
	if student.Gender != "L" || student.Nis != "20260001" || !student.IsActive {
		t.Fatalf("created student = %+v", student)
	}

	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user1.Id, "nis": "9999",
	}), http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user2.Id, "nis": "20260001",
	}), http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": user2.Id, "nis": "20260002", "nisn": "0011223344",
	}), http.StatusConflict, "CONFLICT")

	var got platformv1.GetStudentResponse
	r = s.do(http.MethodGet, "/students/"+student.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &got)
	if got.Student.Id != student.Id {
		t.Fatalf("GetStudent = %+v", got.Student)
	}

	var byUser platformv1.GetStudentByUserResponse
	r = s.do(http.MethodGet, "/students/by-user/"+user1.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &byUser)
	if byUser.Student.Id != student.Id {
		t.Fatalf("GetStudentByUser = %+v", byUser.Student)
	}

	var list platformv1.ListStudentsResponse
	r = s.do(http.MethodGet, "/students?search=Ana", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &list)
	if list.Total != 1 || list.Items[0].Id != student.Id {
		t.Fatalf("ListStudents = %+v", &list)
	}

	var updated platformv1.UpdateStudentResponse
	r = s.do(http.MethodPut, "/students/"+student.Id, token, map[string]any{
		"nis":            "20260001",
		"nisn":           "0011223344",
		"gender":         "P",
		"birth_date":     "2010-05-12",
		"entry_year":     "2026",
		"preferred_name": "Ani",
		"is_active":      false,
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &updated)
	if updated.Student.Gender != "P" || updated.Student.PreferredName != "Ani" || updated.Student.IsActive {
		t.Fatalf("updated student = %+v", updated.Student)
	}

	var deleted platformv1.DeleteStudentResponse
	r = s.do(http.MethodDelete, "/students/"+student.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &deleted)
	if deleted.Id != student.Id {
		t.Fatalf("delete id = %q", deleted.Id)
	}
	s.requireError(s.do(http.MethodGet, "/students/"+student.Id, token, nil), http.StatusNotFound, "NOT_FOUND")

	// gRPC coverage.
	grpcUser := createUserHTTP(t, s, token, "student-grpc@example.com", "student")
	var gCreated platformv1.CreateStudentResponse
	if err := s.grpcCall(token, grpcMethod("StudentService", "CreateStudent"),
		&platformv1.CreateStudentRequest{
			UserId: grpcUser.Id, Nis: "GRPC-001", Gender: "P", EntryYear: "2026",
		}, &gCreated); err != nil {
		t.Fatalf("CreateStudent gRPC: %v", err)
	}
	gID := gCreated.Student.Id
	var gGot platformv1.GetStudentResponse
	if err := s.grpcCall(token, grpcMethod("StudentService", "GetStudent"),
		&platformv1.GetStudentRequest{Id: gID}, &gGot); err != nil {
		t.Fatalf("GetStudent gRPC: %v", err)
	}
	var gByUser platformv1.GetStudentByUserResponse
	if err := s.grpcCall(token, grpcMethod("StudentService", "GetStudentByUser"),
		&platformv1.GetStudentByUserRequest{UserId: grpcUser.Id}, &gByUser); err != nil {
		t.Fatalf("GetStudentByUser gRPC: %v", err)
	}
	if gByUser.Student.Id != gID {
		t.Fatalf("GetStudentByUser gRPC = %+v", gByUser.Student)
	}
	var gList platformv1.ListStudentsResponse
	if err := s.grpcCall(token, grpcMethod("StudentService", "ListStudents"),
		&platformv1.ListStudentsRequest{Search: "GRPC-001", Page: 1, PageSize: 5}, &gList); err != nil {
		t.Fatalf("ListStudents gRPC: %v", err)
	}
	if gList.Total != 1 {
		t.Fatalf("ListStudents gRPC = %+v", &gList)
	}
	var gUpdated platformv1.UpdateStudentResponse
	if err := s.grpcCall(token, grpcMethod("StudentService", "UpdateStudent"),
		&platformv1.UpdateStudentRequest{
			Id: gID, Nis: "GRPC-001", PreferredName: "Gina", IsActive: true,
		}, &gUpdated); err != nil {
		t.Fatalf("UpdateStudent gRPC: %v", err)
	}
	if gUpdated.Student.PreferredName != "Gina" {
		t.Fatalf("UpdateStudent gRPC = %+v", gUpdated.Student)
	}
	notFoundErr := s.grpcCall(token, grpcMethod("StudentService", "GetStudent"),
		&platformv1.GetStudentRequest{Id: "not-a-uuid"}, &platformv1.GetStudentResponse{})
	s.requireGRPCCode(notFoundErr, codes.InvalidArgument)
	if err := s.grpcCall(token, grpcMethod("StudentService", "DeleteStudent"),
		&platformv1.DeleteStudentRequest{Id: gID}, &platformv1.DeleteStudentResponse{}); err != nil {
		t.Fatalf("DeleteStudent gRPC: %v", err)
	}
}

func TestParentsHTTPAndGRPC(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)
	user1 := createUserHTTP(t, s, token, "parent1@example.com", "parent")
	user2 := createUserHTTP(t, s, token, "parent2@example.com", "parent")

	s.requireError(s.do(http.MethodPost, "/parents", token, map[string]any{
		"user_id": user1.Id, "relationship": "uncle",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/parents", token, map[string]any{
		"user_id": "11111111-1111-4111-8111-111111111111",
	}), http.StatusNotFound, "NOT_FOUND")

	var created platformv1.CreateParentResponse
	r := s.do(http.MethodPost, "/parents", token, map[string]any{
		"user_id":      user1.Id,
		"relationship": "MOTHER",
		"occupation":   "Dokter",
		"phone":        "08127777",
		"address":      "Jl. Melati",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &created)
	parent := created.Parent
	if parent.Relationship != "mother" || parent.Occupation != "Dokter" || !parent.IsActive {
		t.Fatalf("created parent = %+v", parent)
	}
	s.requireError(s.do(http.MethodPost, "/parents", token, map[string]any{
		"user_id": user1.Id,
	}), http.StatusConflict, "CONFLICT")

	var defaultParent platformv1.CreateParentResponse
	r = s.do(http.MethodPost, "/parents", token, map[string]any{"user_id": user2.Id})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &defaultParent)
	if defaultParent.Parent.Relationship != "guardian" {
		t.Fatalf("default relationship = %q", defaultParent.Parent.Relationship)
	}

	var got platformv1.GetParentResponse
	r = s.do(http.MethodGet, "/parents/"+parent.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &got)
	if got.Parent.Id != parent.Id {
		t.Fatalf("GetParent = %+v", got.Parent)
	}

	var byUser platformv1.GetParentByUserResponse
	r = s.do(http.MethodGet, "/parents/by-user/"+user1.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &byUser)
	if byUser.Parent.Id != parent.Id {
		t.Fatalf("GetParentByUser = %+v", byUser.Parent)
	}

	var list platformv1.ListParentsResponse
	r = s.do(http.MethodGet, "/parents?search=Dokter", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &list)
	if list.Total != 1 || list.Items[0].Id != parent.Id {
		t.Fatalf("ListParents = %+v", &list)
	}

	var updated platformv1.UpdateParentResponse
	r = s.do(http.MethodPut, "/parents/"+parent.Id, token, map[string]any{
		"relationship": "father",
		"occupation":   "Guru",
		"phone":        "08128888",
		"address":      "Jl. Kenanga",
		"is_active":    false,
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &updated)
	if updated.Parent.Relationship != "father" || updated.Parent.Occupation != "Guru" || updated.Parent.IsActive {
		t.Fatalf("updated parent = %+v", updated.Parent)
	}

	var deleted platformv1.DeleteParentResponse
	r = s.do(http.MethodDelete, "/parents/"+parent.Id, token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &deleted)
	if deleted.Id != parent.Id {
		t.Fatalf("delete id = %q", deleted.Id)
	}
	s.requireError(s.do(http.MethodGet, "/parents/"+parent.Id, token, nil), http.StatusNotFound, "NOT_FOUND")

	// gRPC coverage.
	grpcUser := createUserHTTP(t, s, token, "parent-grpc@example.com", "parent")
	var gCreated platformv1.CreateParentResponse
	if err := s.grpcCall(token, grpcMethod("ParentService", "CreateParent"),
		&platformv1.CreateParentRequest{UserId: grpcUser.Id, Relationship: "father"},
		&gCreated); err != nil {
		t.Fatalf("CreateParent gRPC: %v", err)
	}
	gID := gCreated.Parent.Id
	var gGot platformv1.GetParentResponse
	if err := s.grpcCall(token, grpcMethod("ParentService", "GetParent"),
		&platformv1.GetParentRequest{Id: gID}, &gGot); err != nil {
		t.Fatalf("GetParent gRPC: %v", err)
	}
	var gByUser platformv1.GetParentByUserResponse
	if err := s.grpcCall(token, grpcMethod("ParentService", "GetParentByUser"),
		&platformv1.GetParentByUserRequest{UserId: grpcUser.Id}, &gByUser); err != nil {
		t.Fatalf("GetParentByUser gRPC: %v", err)
	}
	if gByUser.Parent.Id != gID {
		t.Fatalf("GetParentByUser gRPC = %+v", gByUser.Parent)
	}
	var gList platformv1.ListParentsResponse
	if err := s.grpcCall(token, grpcMethod("ParentService", "ListParents"),
		&platformv1.ListParentsRequest{Search: "father", Page: 1, PageSize: 5}, &gList); err != nil {
		t.Fatalf("ListParents gRPC: %v", err)
	}
	if gList.Total < 1 {
		t.Fatalf("ListParents gRPC = %+v", &gList)
	}
	var gUpdated platformv1.UpdateParentResponse
	if err := s.grpcCall(token, grpcMethod("ParentService", "UpdateParent"),
		&platformv1.UpdateParentRequest{
			Id: gID, Relationship: "guardian", Occupation: "Wiraswasta", IsActive: true,
		}, &gUpdated); err != nil {
		t.Fatalf("UpdateParent gRPC: %v", err)
	}
	if gUpdated.Parent.Relationship != "guardian" {
		t.Fatalf("UpdateParent gRPC = %+v", gUpdated.Parent)
	}
	dupErr := s.grpcCall(token, grpcMethod("ParentService", "CreateParent"),
		&platformv1.CreateParentRequest{UserId: grpcUser.Id},
		&platformv1.CreateParentResponse{})
	s.requireGRPCCode(dupErr, codes.AlreadyExists)
	if err := s.grpcCall(token, grpcMethod("ParentService", "DeleteParent"),
		&platformv1.DeleteParentRequest{Id: gID}, &platformv1.DeleteParentResponse{}); err != nil {
		t.Fatalf("DeleteParent gRPC: %v", err)
	}
}
