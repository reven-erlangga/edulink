package data

import (
	"context"
	"sort"
	"sync"

	"github.com/edulink/platform/internal/feature/operations/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository stores operations entities in memory for tests and dev.
type MemoryRepository struct {
	mu               sync.RWMutex
	ppdb             map[string]*biz.PpdbApplication
	attendances      map[string]*biz.StaffAttendance
	leaves           map[string]*biz.TeacherLeave
	extracurriculars map[string]*biz.Extracurricular
	tasks            map[string]*biz.StaffTask
}

// NewMemoryRepository builds an in-memory operations repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		ppdb:             map[string]*biz.PpdbApplication{},
		attendances:      map[string]*biz.StaffAttendance{},
		leaves:           map[string]*biz.TeacherLeave{},
		extracurriculars: map[string]*biz.Extracurricular{},
		tasks:            map[string]*biz.StaffTask{},
	}
}

func (r *MemoryRepository) CreatePpdb(_ context.Context, app *biz.PpdbApplication) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.ppdb {
		if existing.RegistrationNo == app.RegistrationNo {
			return repoerr.ErrConflict
		}
	}
	copied := *app
	r.ppdb[app.ID] = &copied
	return nil
}

func (r *MemoryRepository) GetPpdb(_ context.Context, id string) (*biz.PpdbApplication, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	app, ok := r.ppdb[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	copied := *app
	return &copied, nil
}

func (r *MemoryRepository) ListPpdb(_ context.Context, status string) ([]*biz.PpdbApplication, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.PpdbApplication, 0)
	for _, app := range r.ppdb {
		if status != "" && app.Status != status {
			continue
		}
		copied := *app
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) UpdatePpdb(_ context.Context, app *biz.PpdbApplication) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.ppdb[app.ID]; !ok {
		return repoerr.ErrNotFound
	}
	copied := *app
	r.ppdb[app.ID] = &copied
	return nil
}

func (r *MemoryRepository) GetStaffAttendance(_ context.Context, userID, date string) (*biz.StaffAttendance, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, rec := range r.attendances {
		if rec.UserID == userID && rec.AttendanceDate == date {
			copied := *rec
			return &copied, nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) CreateStaffAttendance(_ context.Context, rec *biz.StaffAttendance) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.attendances {
		if existing.UserID == rec.UserID && existing.AttendanceDate == rec.AttendanceDate {
			return repoerr.ErrConflict
		}
	}
	copied := *rec
	r.attendances[rec.ID] = &copied
	return nil
}

func (r *MemoryRepository) UpdateStaffAttendance(_ context.Context, rec *biz.StaffAttendance) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.attendances[rec.ID]; !ok {
		return repoerr.ErrNotFound
	}
	copied := *rec
	r.attendances[rec.ID] = &copied
	return nil
}

func (r *MemoryRepository) ListStaffAttendances(_ context.Context, filter biz.StaffAttendanceFilter) ([]*biz.StaffAttendance, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.StaffAttendance, 0)
	for _, rec := range r.attendances {
		if filter.Date != "" && rec.AttendanceDate != filter.Date {
			continue
		}
		if filter.UserID != "" && rec.UserID != filter.UserID {
			continue
		}
		copied := *rec
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AttendanceDate == out[j].AttendanceDate {
			return out[i].ID < out[j].ID
		}
		return out[i].AttendanceDate > out[j].AttendanceDate
	})
	return out, nil
}

func (r *MemoryRepository) CreateLeave(_ context.Context, leave *biz.TeacherLeave) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *leave
	r.leaves[leave.ID] = &copied
	return nil
}

func (r *MemoryRepository) GetLeave(_ context.Context, id string) (*biz.TeacherLeave, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	leave, ok := r.leaves[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	copied := *leave
	return &copied, nil
}

func (r *MemoryRepository) ListLeaves(_ context.Context, status string) ([]*biz.TeacherLeave, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.TeacherLeave, 0)
	for _, leave := range r.leaves {
		if status != "" && leave.Status != status {
			continue
		}
		copied := *leave
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) UpdateLeave(_ context.Context, leave *biz.TeacherLeave) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.leaves[leave.ID]; !ok {
		return repoerr.ErrNotFound
	}
	copied := *leave
	r.leaves[leave.ID] = &copied
	return nil
}

func (r *MemoryRepository) CreateExtracurricular(_ context.Context, item *biz.Extracurricular) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *item
	r.extracurriculars[item.ID] = &copied
	return nil
}

func (r *MemoryRepository) ListExtracurriculars(_ context.Context) ([]*biz.Extracurricular, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.Extracurricular, 0, len(r.extracurriculars))
	for _, item := range r.extracurriculars {
		copied := *item
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) CreateTask(_ context.Context, task *biz.StaffTask) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *task
	r.tasks[task.ID] = &copied
	return nil
}

func (r *MemoryRepository) GetTask(_ context.Context, id string) (*biz.StaffTask, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	task, ok := r.tasks[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	copied := *task
	return &copied, nil
}

func (r *MemoryRepository) ListTasks(_ context.Context, filter biz.TaskFilter) ([]*biz.StaffTask, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.StaffTask, 0)
	for _, task := range r.tasks {
		if filter.Status != "" && task.Status != filter.Status {
			continue
		}
		if filter.AssigneeUserID != "" && task.AssigneeUserID != filter.AssigneeUserID {
			continue
		}
		copied := *task
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) UpdateTask(_ context.Context, task *biz.StaffTask) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[task.ID]; !ok {
		return repoerr.ErrNotFound
	}
	copied := *task
	r.tasks[task.ID] = &copied
	return nil
}

func (r *MemoryRepository) DeleteTask(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[id]; !ok {
		return repoerr.ErrNotFound
	}
	delete(r.tasks, id)
	return nil
}
