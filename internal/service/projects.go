package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nickbg321/project-tracker-api/internal/db"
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

// Validate reports values that the methods taking a ProjectQuery reject.
func (q ProjectQuery) Validate() error { return check(q) }

// ListProjects returns a page of projects with its total. Use FindProjects or
// CountProjects when only one of the two is needed.
func (s *Service) ListProjects(ctx context.Context, q ProjectQuery) (Page[Project], error) {
	items, err := s.FindProjects(ctx, q)
	if err != nil {
		return Page[Project]{}, err
	}
	total, err := s.CountProjects(ctx, q)
	if err != nil {
		return Page[Project]{}, err
	}
	limit, offset := q.values()
	return Page[Project]{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// FindProjects returns the projects on one page, newest first.
func (s *Service) FindProjects(ctx context.Context, q ProjectQuery) ([]Project, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	limit, offset := q.values()
	rows, err := s.store.ListProjects(ctx, db.ListProjectsParams{
		Search: searchPattern(q.Q), Status: (*string)(q.Status), Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	items := make([]Project, len(rows))
	for i, row := range rows {
		items[i] = toProject(row)
	}
	return items, nil
}

// CountProjects counts the matches on all pages.
func (s *Service) CountProjects(ctx context.Context, q ProjectQuery) (int64, error) {
	if err := q.Validate(); err != nil {
		return 0, err
	}
	return s.store.CountProjects(ctx, db.CountProjectsParams{Search: searchPattern(q.Q), Status: (*string)(q.Status)})
}

// ProjectsByID finds many projects at once. Those that do not exist are missing
// from the result.
func (s *Service) ProjectsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Project, error) {
	rows, err := s.store.GetProjects(ctx, ids)
	if err != nil {
		return nil, err
	}
	projects := make(map[uuid.UUID]Project, len(rows))
	for _, row := range rows {
		projects[row.ID] = toProject(row)
	}
	return projects, nil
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
