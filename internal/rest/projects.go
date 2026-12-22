package rest

import (
	"context"

	"github.com/nickbg321/project-tracker-api/internal/rest/api"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

func (h *handler) ListProjects(ctx context.Context, r api.ListProjectsRequestObject) (api.ListProjectsResponseObject, error) {
	page, err := h.svc.ListProjects(ctx, service.ProjectQuery{
		Q:           text(r.Params.Q),
		Status:      (*service.ProjectStatus)(r.Params.Status),
		PageRequest: service.PageRequest{Limit: r.Params.Limit, Offset: r.Params.Offset},
	})
	if err != nil {
		return nil, err
	}
	return api.ListProjects200JSONResponse{
		Items: mapSlice(page.Items, toProject), Total: page.Total, Limit: page.Limit, Offset: page.Offset,
	}, nil
}

func (h *handler) CreateProject(ctx context.Context, r api.CreateProjectRequestObject) (api.CreateProjectResponseObject, error) {
	p, err := h.svc.CreateProject(ctx, projectInput(r.Body))
	if err != nil {
		return nil, err
	}
	return api.CreateProject201JSONResponse(toProject(p)), nil
}

func (h *handler) GetProject(ctx context.Context, r api.GetProjectRequestObject) (api.GetProjectResponseObject, error) {
	p, err := h.svc.GetProject(ctx, r.ProjectId)
	if err != nil {
		return nil, err
	}
	return api.GetProject200JSONResponse(toProject(p)), nil
}

func (h *handler) UpdateProject(ctx context.Context, r api.UpdateProjectRequestObject) (api.UpdateProjectResponseObject, error) {
	p, err := h.svc.UpdateProject(ctx, r.ProjectId, service.ProjectPatch{Name: r.Body.Name, Description: r.Body.Description})
	if err != nil {
		return nil, err
	}
	return api.UpdateProject200JSONResponse(toProject(p)), nil
}

func (h *handler) DeleteProject(ctx context.Context, r api.DeleteProjectRequestObject) (api.DeleteProjectResponseObject, error) {
	if err := h.svc.DeleteProject(ctx, r.ProjectId); err != nil {
		return nil, err
	}
	return api.DeleteProject204Response{}, nil
}

// text returns an optional string, or "" when it was left out.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func projectInput(b *api.ProjectInput) service.ProjectInput {
	in := service.ProjectInput{Name: b.Name}
	if b.Description != nil {
		in.Description = *b.Description
	}
	return in
}

func toProject(p service.Project) api.Project {
	return api.Project{
		Id:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Status:      api.ProjectStatus(p.Status),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}
