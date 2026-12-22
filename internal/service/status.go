package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/nickbg321/project-tracker-api/internal/db"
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

// addTask runs add, which adds a task to the project, and updates the project's
// status to match. Either all of it happens or none.
//
// The project stays locked until the end, here and in changeTask. Otherwise two
// simultaneous changes would not see each other, and could leave the wrong status.
func (s *Service) addTask(ctx context.Context, projectID uuid.UUID, add func(db.Querier) error) error {
	return s.store.InTx(ctx, func(q db.Querier) error {
		status, err := q.LockProject(ctx, projectID)
		if err != nil {
			return orNotFound(err, "project")
		}
		return changeLocked(ctx, q, projectID, status, add)
	})
}

// changeTask is like addTask, for a change to an existing task or its deletion.
func (s *Service) changeTask(ctx context.Context, id uuid.UUID, change func(db.Querier) error) error {
	return s.store.InTx(ctx, func(q db.Querier) error {
		project, err := q.LockProjectOfTask(ctx, id)
		if err != nil {
			return orNotFound(err, "task")
		}
		return changeLocked(ctx, q, project.ID, project.Status, change)
	})
}

// changeLocked runs change and updates the status of the project, which must be
// locked and have the status current.
func changeLocked(ctx context.Context, q db.Querier, projectID uuid.UUID, current string, change func(db.Querier) error) error {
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
}
