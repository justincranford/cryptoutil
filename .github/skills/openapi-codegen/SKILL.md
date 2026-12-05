---
name: openapi-codegen
description: "Generate oapi-codegen configuration files and OpenAPI 3.0.3 spec skeletons for cryptoutil services. Use when creating or extending service APIs to produce the three standard configs (server/models/client) and a baseline spec with dual /service/ and /browser/ server URLs."
argument-hint: "[service-name]"
---

Generate oapi-codegen configuration files and OpenAPI spec skeletons for cryptoutil services.

## Purpose

Use when creating a new service or adding API endpoints. Generates the 3 standard
oapi-codegen config files and a baseline OpenAPI 3.0.3 spec.

## Key Rules

- OpenAPI version MUST be 3.0.3 (NOT 2.0/Swagger, NOT 3.1.x)
- Generate THREE config files: server (`strict-server: true`), models, client
- Define both `/browser/api/v1` and `/service/api/v1` server URLs in the same spec; keep paths relative to those base URLs
- Content type: `application/json` ONLY (no form, multipart, or other types)
- `strict-server: true` is MANDATORY in server config
- All `openapi-gen_config*.yaml` MUST include the base initialisms in [OpenAPI instructions](../../instructions/02-04.openapi.instructions.md)
- The snippets below show core fields only; retain the shared `output-options` and initialisms from the service template.

## Three Config Files Per Service

### 1. Server Config: `openapi-gen_config_server.yaml`

```yaml
package: server
generate:
  fiber-server: true
  strict-server: true
  embedded-spec: true
  models: true
output: server/server.gen.go
```

### 2. Models Config: `openapi-gen_config_models.yaml`

```yaml
package: models
generate:
  models: true
output: models/models.gen.go
```

### 3. Client Config: `openapi-gen_config_client.yaml`

```yaml
package: client
generate:
  client: true
  models: true
output: client/client.gen.go
```

## OpenAPI Spec Skeleton

`openapi_spec.yaml`:

```yaml
openapi: "3.0.3"
info:
  title: SERVICE-NAME API
  version: "1.0"
servers:
  - url: /browser/api/v1
  - url: /service/api/v1
paths:
  /resources:
    get:
      operationId: listResources
      summary: List resources
      parameters:
        - name: page
          in: query
          schema: {type: integer, default: 1, minimum: 1}
        - name: size
          in: query
          schema: {type: integer, default: 50, minimum: 1, maximum: 1000}
      responses:
        "200":
          description: Success
          content:
            application/json:
              schema:
                $ref: "openapi_spec_components.yaml#/components/schemas/ResourceListResponse"
        "400":
          $ref: "openapi_spec_components.yaml#/components/responses/BadRequest"
        "500":
          $ref: "openapi_spec_components.yaml#/components/responses/InternalServerError"
```

`openapi_spec_components.yaml`:

```yaml
components:
  schemas:
    Resource:
      type: object
      required: [id]
      properties:
        id: {type: string, format: uuid}
    ResourceListResponse:
      type: object
      required: [items, pagination]
      properties:
        items:
          type: array
          items: {$ref: "#/components/schemas/Resource"}
        pagination: {$ref: "#/components/schemas/Pagination"}
    Error:
      type: object
      required: [code, message]
      properties:
        code: {type: string}
        message: {type: string}
        details: {type: object, additionalProperties: true}
        requestId: {type: string, format: uuid}
    Pagination:
      type: object
      required: [page, size, total]
      properties:
        page: {type: integer}
        size: {type: integer}
        total: {type: integer}
  responses:
    BadRequest:
      description: Validation error
      content:
        application/json:
          schema: {$ref: "#/components/schemas/Error"}
    InternalServerError:
      description: Internal server error
      content:
        application/json:
          schema: {$ref: "#/components/schemas/Error"}
```

## Mandatory Checklist

- [ ] `openapi-gen_config_server.yaml` created with `fiber-server: true` and `strict-server: true`, output `server/server.gen.go`
- [ ] `openapi-gen_config_models.yaml` created with `models: true`, output `models/models.gen.go`
- [ ] `openapi-gen_config_client.yaml` created with `client: true`, output `client/client.gen.go`
- [ ] `openapi_spec.yaml` defines `/browser/api/v1` and `/service/api/v1` server URLs, with endpoint paths relative to those URLs
- [ ] `openapi_spec_components.yaml` — `Error` schema with `code`, `message`, `details`, `requestId` present
- [ ] All list endpoints include `page` (default 1) and `size` (default 50, max 1000) query params
- [ ] A Go file in the API package contains directives for all three generator configurations
- [ ] `go generate -n` lists all three commands and generation produces the expected files

## Generate Code

Create a `generate.go` in the API package with one `//go:generate` directive per configuration,
following [the Skeleton template](../../../api/skeleton-template/generate.go) and its pinned generator.
Run `go generate -n ./api/<service>` and verify all three commands are listed, then run
`go generate ./api/<service>` and verify the configured server, model, and client outputs exist.
YAML files alone do not make a Go package, and a successful `go generate ./api/...` can skip them.

Use the standard error schema above and the status code table in [OpenAPI instructions](../../instructions/02-04.openapi.instructions.md) when generating responses.
