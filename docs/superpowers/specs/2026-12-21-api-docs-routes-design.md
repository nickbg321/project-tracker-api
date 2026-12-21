# API docs at the API URLs: design

**Status:** approved on 2026-12-21

**Intent:** in development, opening an API's own URL in a browser explains that API: `/api` for REST, `/graphql` for
GraphQL.

## Behaviour

| Route | `DEBUG=true` | `DEBUG=false` |
|---|---|---|
| `GET /api` | Swagger UI with the contract | 404 |
| `GET /api/openapi.yaml` | the contract itself | 404 |
| `GET /graphql` | the GraphQL playground, also when the URL has a `query` | 405 |
| `GET /playground` | 404, no redirect | 404 |

- The contract's server URL becomes `/api`, so that "Try it out" works on any host and port.
- The contract is embedded in the binary, like the migrations. `.dockerignore` must let `api/` into the image build.

**Not included:** running GraphQL queries with GET, and docs in production.

## Approaches

- **`swaggest/swgui` (chosen):** a plain `http.Handler`, maintained, with Swagger UI 5 embedded, so it needs no CDN.
- **`oaswrap/spec-ui` with Scalar:** looks more modern, but is still v0.2 and embeds about 5 MB.
- **`swaggo/echo-swagger`:** built around docs generated from Go comments; this contract is written by hand.
