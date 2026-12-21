package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"projects-and-tasks-api/internal/db"
)

// Project groups tasks.
type Project struct {
	ID                   uuid.UUID
	Name, Description    string
	Status               ProjectStatus // follows from the tasks
	CreatedAt, UpdatedAt time.Time
}

// ProjectInput holds the values of a new project. Names are unique, ignoring
// case, and lose any surrounding white space.
type ProjectInput struct {
	Name        string `validate:"notblank,nonul,max=200"`
	Description string `validate:"nonul,max=5000"`
}

// ProjectPatch changes a project. Nil fields keep their value.
type ProjectPatch struct {
	Name        *string `validate:"omitempty,notblank,nonul,max=200"`
	Description *string `validate:"omitempty,nonul,max=5000"`
}

// ProjectQuery selects projects. A nil Status matches everything, and so does a
// blank Q.
type ProjectQuery struct {
	Q      string         `validate:"nonul,max=200"` // text in the name or description, ignoring case
	Status *ProjectStatus `validate:"omitempty,oneof=pending completed"`
	PageRequest
}

func (s *Service) ListProjects(ctx context.Context, q ProjectQuery) (Page[Project], error) {
	if err := check(q); err != nil {
		return Page[Project]{}, err
	}
	limit, offset := q.values()
	status := (*string)(q.Status)
	search := searchPattern(q.Q)
	rows, err := s.store.ListProjects(ctx, db.ListProjectsParams{Search: search, Status: status, Limit: limit, Offset: offset})
	if err != nil {
		return Page[Project]{}, err
	}
	total, err := s.store.CountProjects(ctx, db.CountProjectsParams{Search: search, Status: status})
	if err != nil {
		return Page[Project]{}, err
	}
	items := make([]Project, len(rows))
	for i, row := range rows {
		items[i] = toProject(row)
	}
	return Page[Project]{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (s *Service) CreateProject(ctx context.Context, in ProjectInput) (Project, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := check(in); err != nil {
		return Project{}, err
	}
	row, err := s.store.CreateProject(ctx, db.CreateProjectParams(in))
	return toProject(row), orNameTaken(err)
}

func (s *Service) GetProject(ctx context.Context, id uuid.UUID) (Project, error) {
	row, err := s.store.GetProject(ctx, id)
	return toProject(row), orNotFound(err, "project")
}

// UpdateProject applies the patch. An empty patch changes nothing.
func (s *Service) UpdateProject(ctx context.Context, id uuid.UUID, patch ProjectPatch) (Project, error) {
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		patch.Name = &name
	}
	if err := check(patch); err != nil {
		return Project{}, err
	}
	if patch == (ProjectPatch{}) {
		return s.GetProject(ctx, id)
	}
	row, err := s.store.UpdateProject(ctx, db.UpdateProjectParams{ID: id, Name: patch.Name, Description: patch.Description})
	return toProject(row), orNameTaken(orNotFound(err, "project"))
}

// DeleteProject also deletes the project's tasks.
func (s *Service) DeleteProject(ctx context.Context, id uuid.UUID) error {
	n, err := s.store.DeleteProject(ctx, id)
	if err == nil && n == 0 {
		return &NotFoundError{Resource: "project"}
	}
	return err
}

// orNameTaken turns a duplicate name into a ConflictError.
func orNameTaken(err error) error {
	if violates(err, "projects_name_unique") {
		return &ConflictError{Code: CodeProjectNameTaken, Message: "a project with this name already exists"}
	}
	return err
}

func toProject(p db.Project) Project {
	return Project{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Status:      ProjectStatus(p.Status),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}
