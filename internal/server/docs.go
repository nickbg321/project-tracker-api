package server

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/swaggest/swgui"
	"github.com/swaggest/swgui/v5emb"

	"projects-and-tasks-api/api"
	"projects-and-tasks-api/internal/rest"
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
		SettingsUI: map[string]string{ // JavaScript values
			"defaultModelsExpandDepth": "1",    // swgui hides the models by default
			"tryItOutEnabled":          "true", // no need to click "Try it out" first
			"displayRequestDuration":   "true",
		},
	})
	e.GET(rest.BasePath, echo.WrapHandler(http.StripPrefix(rest.BasePath, ui)))
	e.GET(assetsPath+"/*", echo.WrapHandler(http.StripPrefix(assetsPath, ui)))
}
