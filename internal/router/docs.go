package router

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/swaggest/swgui"
	"github.com/swaggest/swgui/v5emb"

	"github.com/nickbg321/project-tracker-api/api"
	"github.com/nickbg321/project-tracker-api/internal/rest"
)

// addRESTDocs serves Swagger UI at the base path of the REST API, and the contract that it shows.
func addRESTDocs(e *echo.Echo) {
	const (
		contractPath = rest.BasePath + "/openapi.yaml"
		assetsPath   = rest.BasePath + "/docs"
	)
	e.GET(contractPath, func(c *echo.Context) error {
		return c.Blob(http.StatusOK, "application/yaml", api.OpenAPI)
	})

	// The page and its assets have different prefixes. Both are removed, so the UI itself is at "/".
	ui := v5emb.NewHandlerWithConfig(swgui.Config{
		Title:            apiTitle,
		SwaggerJSON:      contractPath,
		BasePath:         assetsPath,
		InternalBasePath: "/",
	})
	e.GET(rest.BasePath, echo.WrapHandler(http.StripPrefix(rest.BasePath, ui)))
	e.GET(assetsPath+"/*", echo.WrapHandler(http.StripPrefix(assetsPath, ui)))
}
