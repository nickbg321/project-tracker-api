package service

import (
	"context"

	"github.com/google/uuid"

	"projects-and-tasks-api/internal/db"
)

// ProjectStatus says whether the work on a project is finished. It follows
// from the project's tasks and is stored with the project.
type ProjectStatus string

const (
	ProjectPending   ProjectStatus = "pending"
	ProjectCompleted ProjectStatus = "completed"
)

// projectStatus is the rule: a project is completed when it has tasks and all
// of them are done. Migration 00003 and db/fixtures/dev.sql repeat it in SQL.
func projectStatus(total, unfinished int64) ProjectStatus {
	if total > 0 && unfinished == 0 {
		return ProjectCompleted
	}
	return ProjectPending
}

// changeTasks runs change, which adds, changes or deletes tasks of a project,
// and updates the project's status to match. Either all of it happens or none.
// A missing project is reported as a missing resource.
//
// The project stays locked until the end. Otherwise two simultaneous changes
// would not see each other, and could leave the wrong status.
func (s *Service) changeTasks(ctx context.Context, projectID uuid.UUID, resource string, change func(db.Querier) error) error {
	return s.store.InTx(ctx, func(q db.Querier) error {
		current, err := q.LockProject(ctx, projectID)
		if err != nil {
			return orNotFound(err, resource)
		}
		if err := change(q); err != nil {
			return err
		}
		tasks, err := q.CountProjectTasks(ctx, projectID)
		if err != nil {
			return err
		}
		status := string(projectStatus(tasks.Total, tasks.Unfinished))
		if status == current {
			return nil
		}
		return q.SetProjectStatus(ctx, db.SetProjectStatusParams{ID: projectID, Status: status})
	})
}
