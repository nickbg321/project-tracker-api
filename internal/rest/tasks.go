package rest

import (
	"context"
	"time"

	"github.com/oapi-codegen/nullable"
	"github.com/oapi-codegen/runtime/types"

	"projects-and-tasks-api/internal/api"
	"projects-and-tasks-api/internal/service"
)

func (h *handler) ListTasks(ctx context.Context, r api.ListTasksRequestObject) (api.ListTasksResponseObject, error) {
	page, err := h.svc.ListTasks(ctx, r.ProjectId, service.TaskQuery{
		Q:           text(r.Params.Q),
		Status:      (*service.Status)(r.Params.Status),
		Overdue:     r.Params.Overdue,
		PageRequest: service.PageRequest{Limit: r.Params.Limit, Offset: r.Params.Offset},
	})
	if err != nil {
		return nil, err
	}
	return api.ListTasks200JSONResponse{
		Items: mapSlice(page.Items, toTask), Total: page.Total, Limit: page.Limit, Offset: page.Offset,
	}, nil
}

func (h *handler) CreateTask(ctx context.Context, r api.CreateTaskRequestObject) (api.CreateTaskResponseObject, error) {
	t, err := h.svc.CreateTask(ctx, r.ProjectId, taskInput(r.Body))
	if err != nil {
		return nil, err
	}
	return api.CreateTask201JSONResponse(toTask(t)), nil
}

func (h *handler) GetTask(ctx context.Context, r api.GetTaskRequestObject) (api.GetTaskResponseObject, error) {
	t, err := h.svc.GetTask(ctx, r.ProjectId, r.TaskId)
	if err != nil {
		return nil, err
	}
	return api.GetTask200JSONResponse(toTask(t)), nil
}

func (h *handler) UpdateTask(ctx context.Context, r api.UpdateTaskRequestObject) (api.UpdateTaskResponseObject, error) {
	t, err := h.svc.UpdateTask(ctx, r.ProjectId, r.TaskId, taskPatch(r.Body))
	if err != nil {
		return nil, err
	}
	return api.UpdateTask200JSONResponse(toTask(t)), nil
}

func (h *handler) DeleteTask(ctx context.Context, r api.DeleteTaskRequestObject) (api.DeleteTaskResponseObject, error) {
	if err := h.svc.DeleteTask(ctx, r.ProjectId, r.TaskId); err != nil {
		return nil, err
	}
	return api.DeleteTask204Response{}, nil
}

func taskInput(b *api.TaskInput) service.TaskInput {
	return service.TaskInput{
		Description: b.Description,
		DueDate:     toTime(b.DueDate),
		Status:      (*service.Status)(b.Status),
	}
}

func taskPatch(b *api.TaskPatch) service.TaskPatch {
	return service.TaskPatch{
		Description:  b.Description,
		DueDate:      toTime(b.DueDate),
		ClearDueDate: b.DueDate.IsNull(),
		Status:       (*service.Status)(b.Status),
	}
}

// toTime returns nil for a date that is missing or null.
func toTime(d nullable.Nullable[types.Date]) *time.Time {
	date, err := d.Get()
	if err != nil {
		return nil
	}
	return &date.Time
}

func toTask(t service.Task) api.Task {
	task := api.Task{
		Id:          t.ID,
		ProjectId:   t.ProjectID,
		Description: t.Description,
		Status:      api.TaskStatus(t.Status),
		Overdue:     t.Overdue,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
	if t.DueDate != nil {
		task.DueDate = &types.Date{Time: *t.DueDate}
	}
	return task
}
