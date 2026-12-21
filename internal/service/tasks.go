package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"projects-and-tasks-api/internal/db"
)

// Status is a task's progress. Lateness is separate: see Task.Overdue.
type Status string

const (
	StatusOpen       Status = "open"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
)

// Task is a piece of work in a project.
type Task struct {
	ID, ProjectID        uuid.UUID
	Description          string
	DueDate              *time.Time // a calendar date; the time of day means nothing
	Status               Status
	Overdue              bool // due before today in UTC, and not done
	CreatedAt, UpdatedAt time.Time
}

// TaskInput holds the values of a new task.
type TaskInput struct {
	Description string `validate:"notblank,nonul,max=5000"`
	DueDate     *time.Time
	Status      *Status `validate:"omitempty,oneof=open in_progress done"` // nil means open
}

// TaskPatch changes a task. Nil fields keep their value.
type TaskPatch struct {
	Description  *string `validate:"omitempty,notblank,nonul,max=5000"`
	DueDate      *time.Time
	ClearDueDate bool    // removes the due date; DueDate is then ignored
	Status       *Status `validate:"omitempty,oneof=open in_progress done"`
}

// TaskQuery selects tasks. Nil filters match everything, and so does a blank Q.
type TaskQuery struct {
	Q       string  `validate:"nonul,max=200"` // text in the description, ignoring case
	Status  *Status `validate:"omitempty,oneof=open in_progress done"`
	Overdue *bool
	PageRequest
}

// Validate reports values that the methods taking a TaskQuery reject.
func (q TaskQuery) Validate() error { return check(q) }

func (s *Service) ListTasks(ctx context.Context, projectID uuid.UUID, q TaskQuery) (Page[Task], error) {
	if err := q.Validate(); err != nil {
		return Page[Task]{}, err
	}
	if _, err := s.GetProject(ctx, projectID); err != nil {
		return Page[Task]{}, err
	}
	limit, offset := q.values()
	status := (*string)(q.Status)
	search := searchPattern(q.Q)
	rows, err := s.store.ListTasks(ctx, db.ListTasksParams{
		ProjectID: projectID, Search: search, Status: status, Overdue: q.Overdue, Limit: limit, Offset: offset,
	})
	if err != nil {
		return Page[Task]{}, err
	}
	total, err := s.store.CountTasks(ctx, db.CountTasksParams{
		ProjectID: projectID, Search: search, Status: status, Overdue: q.Overdue,
	})
	if err != nil {
		return Page[Task]{}, err
	}
	items := make([]Task, len(rows))
	for i, row := range rows {
		items[i] = toTask(db.GetTaskRow(row))
	}
	return Page[Task]{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// TasksByProject lists the tasks of many projects at once, newest first. The
// limit and offset apply to each project. Projects that have no matching tasks,
// or do not exist, are missing from the result.
func (s *Service) TasksByProject(ctx context.Context, projectIDs []uuid.UUID, q TaskQuery) (map[uuid.UUID][]Task, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	limit, offset := q.values()
	rows, err := s.store.ListTasksOfProjects(ctx, db.ListTasksOfProjectsParams{
		ProjectIds: projectIDs, Search: searchPattern(q.Q), Status: (*string)(q.Status), Overdue: q.Overdue,
		Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	tasks := map[uuid.UUID][]Task{}
	for _, row := range rows {
		tasks[row.ProjectID] = append(tasks[row.ProjectID], toTask(db.GetTaskRow(row)))
	}
	return tasks, nil
}

// TaskCountsByProject counts the matches of many projects at once, on all pages.
// Projects without any are missing from the result.
func (s *Service) TaskCountsByProject(ctx context.Context, projectIDs []uuid.UUID, q TaskQuery) (map[uuid.UUID]int64, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.store.CountTasksOfProjects(ctx, db.CountTasksOfProjectsParams{
		ProjectIds: projectIDs, Search: searchPattern(q.Q), Status: (*string)(q.Status), Overdue: q.Overdue,
	})
	if err != nil {
		return nil, err
	}
	counts := make(map[uuid.UUID]int64, len(rows))
	for _, row := range rows {
		counts[row.ProjectID] = row.Total
	}
	return counts, nil
}

func (s *Service) CreateTask(ctx context.Context, projectID uuid.UUID, in TaskInput) (Task, error) {
	if err := check(in); err != nil {
		return Task{}, err
	}
	var task Task
	err := s.changeTasks(ctx, projectID, "project", func(q db.Querier) error {
		row, err := q.CreateTask(ctx, db.CreateTaskParams{
			ProjectID:   projectID,
			Description: in.Description,
			DueDate:     in.DueDate,
			Status:      string(deref(in.Status, StatusOpen)),
		})
		task = toTask(db.GetTaskRow(row))
		return err
	})
	return task, err
}

// GetTask finds a task within its project. A task of another project counts as
// not found, here and in UpdateTask and DeleteTask.
func (s *Service) GetTask(ctx context.Context, projectID, id uuid.UUID) (Task, error) {
	row, err := s.store.GetTask(ctx, db.GetTaskParams{ProjectID: projectID, ID: id})
	return toTask(row), orNotFound(err, "task")
}

// UpdateTask applies the patch. An empty patch changes nothing.
func (s *Service) UpdateTask(ctx context.Context, projectID, id uuid.UUID, patch TaskPatch) (Task, error) {
	if err := check(patch); err != nil {
		return Task{}, err
	}
	if patch == (TaskPatch{}) {
		return s.GetTask(ctx, projectID, id)
	}
	if patch.ClearDueDate {
		patch.DueDate = nil
	}
	var task Task
	update := func(q db.Querier) error {
		row, err := q.UpdateTask(ctx, db.UpdateTaskParams{
			ProjectID:   projectID,
			ID:          id,
			Description: patch.Description,
			SetDueDate:  patch.ClearDueDate || patch.DueDate != nil,
			DueDate:     patch.DueDate,
			Status:      (*string)(patch.Status),
		})
		task = toTask(db.GetTaskRow(row))
		return orNotFound(err, "task")
	}
	var err error
	if patch.Status == nil { // so the project's status cannot change
		err = update(s.store)
	} else {
		err = s.changeTasks(ctx, projectID, "task", update)
	}
	return task, err
}

func (s *Service) DeleteTask(ctx context.Context, projectID, id uuid.UUID) error {
	return s.changeTasks(ctx, projectID, "task", func(q db.Querier) error {
		n, err := q.DeleteTask(ctx, db.DeleteTaskParams{ProjectID: projectID, ID: id})
		if err == nil && n == 0 {
			return &NotFoundError{Resource: "task"}
		}
		return err
	})
}

// toTask takes GetTaskRow because sqlc gives every task query its own,
// identical row type; callers convert the others to it.
func toTask(t db.GetTaskRow) Task {
	return Task{
		ID:          t.ID,
		ProjectID:   t.ProjectID,
		Description: t.Description,
		DueDate:     t.DueDate,
		Status:      Status(t.Status),
		Overdue:     t.Overdue,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}
