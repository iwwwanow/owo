package openapi31

// gatewaySpecJSON is the declarative OpenAPI 3.1 gateway specification source.
var gatewaySpecJSON = `{
  "openapi": "3.1.0",
  "info": {
    "description": "File-based portfolio web server HTTP API.\nThe server renders HTML pages from files in PUBLIC_DIR; the same routes expose a JSON page-items API (?api), raw files (?static), image resizing, SEO routes (/robots.txt, /sitemap.xml) and token-protected admin routes (/backup, /cache/clear).",
    "title": "owo",
    "contact": {},
    "version": "dev"
  },
  "paths": {
    "/": {
      "get": {
        "description": "Same handler as GET /{path} with the empty path: renders the uploads root HTML page, page items JSON with api, or the raw/resized file with static. Only GET is documented; the handler does not reject other methods.",
        "tags": [
          "pages"
        ],
        "summary": "Render the uploads root page",
        "parameters": [
          {
            "name": "api",
            "in": "query",
            "required": false,
            "description": "Return page items JSON (presence flag)",
            "schema": {
              "type": "boolean"
            }
          },
          {
            "name": "static",
            "in": "query",
            "required": false,
            "description": "Serve a raw file from uploads root (presence flag)",
            "schema": {
              "type": "boolean"
            }
          },
          {
            "name": "width",
            "in": "query",
            "required": false,
            "description": "Target image width for resize (requires static)",
            "schema": {
              "type": "integer"
            }
          },
          {
            "name": "height",
            "in": "query",
            "required": false,
            "description": "Target image height for resize (requires static)",
            "schema": {
              "type": "integer"
            }
          }
        ],
        "responses": {
          "200": {
            "description": "Page items JSON when api is present; HTML page or raw/resized file otherwise",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiPageItems"
                }
              }
            }
          },
          "404": {
            "description": "JSON error when api is present; HTML 404 page otherwise",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiError"
                }
              }
            }
          },
          "500": {
            "description": "Internal server error (HTML page for page render errors)",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/admin/extensions": {
      "get": {
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "description": "Lists extensions discovered in uploads. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset or gateway.extensions is inactive.",
        "tags": [
          "admin"
        ],
        "summary": "List extensions",
        "responses": {
          "200": {
            "description": "OK",
            "content": {
              "application/json": {
                "schema": {
                  "type": "array",
                  "items": {
                    "$ref": "#/components/schemas/gateway.extensionStatus"
                  }
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "internal error",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/admin/extensions/install": {
      "post": {
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "description": "Installs a local uploads-relative source directory into the target path. Requires Authorization: Bearer <ADMIN_TOKEN>.",
        "tags": [
          "admin"
        ],
        "summary": "Install an extension",
        "responses": {
          "200": {
            "description": "OK",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            }
          },
          "400": {
            "description": "invalid manifest or request",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "409": {
            "description": "target already exists",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "413": {
            "description": "limit exceeded",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "internal error",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        },
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/gateway.extensionInstallRequest"
              }
            }
          },
          "description": "install request"
        }
      }
    },
    "/admin/extensions/item/{path}": {
      "get": {
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "description": "Returns one extension status by uploads-relative path. Path segments are URL-escaped.",
        "tags": [
          "admin"
        ],
        "summary": "Get extension status",
        "parameters": [
          {
            "name": "path",
            "in": "path",
            "required": true,
            "description": "uploads-relative extension path",
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "description": "OK",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            }
          },
          "400": {
            "description": "invalid path",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "internal error",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      },
      "patch": {
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "description": "Applies enabled/trusted/allowlist/params changes. Missing fields stay unchanged; allowlist [] clears; params.<name> null resets to default; params and allowlist null are rejected.",
        "tags": [
          "admin"
        ],
        "summary": "Update extension owner config",
        "parameters": [
          {
            "name": "path",
            "in": "path",
            "required": true,
            "description": "uploads-relative extension path",
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "description": "OK",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            }
          },
          "400": {
            "description": "invalid request or patch",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "internal error",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        },
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/gateway.extensionConfigPatch"
              }
            }
          },
          "description": "owner config patch"
        }
      }
    },
    "/admin/extensions/update": {
      "post": {
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "description": "Updates an existing extension from a local uploads-relative source while preserving owner config.",
        "tags": [
          "admin"
        ],
        "summary": "Update an extension",
        "responses": {
          "200": {
            "description": "OK",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            }
          },
          "400": {
            "description": "invalid manifest or request",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "413": {
            "description": "limit exceeded",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "internal error",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        },
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/gateway.extensionInstallRequest"
              }
            }
          },
          "description": "update request"
        }
      }
    },
    "/assets/{path}": {
      "get": {
        "description": "Serves application static files from STATIC_DIR under /assets/ without a page render. Symlinks resolving outside the static root are rejected with 404. Only GET is documented; the handler does not reject other methods.",
        "tags": [
          "static"
        ],
        "summary": "Serve a static file",
        "parameters": [
          {
            "name": "path",
            "in": "path",
            "required": true,
            "description": "Static file path under /assets/",
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "description": "Static file",
            "content": {
              "application/zip": {
                "schema": {
                  "type": "string",
                  "format": "binary"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/backup": {
      "get": {
        "summary": "List backup groups",
        "description": "Returns the backup group index. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset.",
        "tags": [
          "admin"
        ],
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "responses": {
          "200": {
            "description": "Backup group index",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.backupIndex"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "backup failed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/cache/clear": {
      "post": {
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "description": "Clears and recreates the image resize cache directory. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset.",
        "tags": [
          "admin"
        ],
        "summary": "Clear the image cache",
        "responses": {
          "204": {
            "description": "cache cleared",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found (ADMIN_TOKEN is unset)",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "cache clear failed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/robots.txt": {
      "get": {
        "description": "Allows crawling and points to /sitemap.xml. Only GET and HEAD are allowed; other methods return 405.",
        "tags": [
          "seo"
        ],
        "summary": "Serve robots.txt",
        "responses": {
          "200": {
            "description": "robots.txt contents",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/sitemap.xml": {
      "get": {
        "description": "Returns a sitemap of visible pages with transliterated URLs. Skips dot-hidden resources, does not recurse into directory symlinks, and caps output at 50000 URLs. Only GET and HEAD are allowed; other methods return 405.",
        "tags": [
          "seo"
        ],
        "summary": "Serve sitemap.xml",
        "responses": {
          "200": {
            "description": "sitemap XML",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/{path}": {
      "get": {
        "description": "Renders the owo HTML page for the resource at path. When the api query parameter is present, returns the page metadata and resource groups as JSON. When the static query parameter is present, serves the raw file from uploads instead (static takes precedence over api). With static plus width and/or height, images are resized (images only; video requests return the original file). The empty path is the uploads root (/). The path may contain nested segments (shown without slashes in this path template); only GET is documented, and the handler does not reject other methods.",
        "tags": [
          "pages"
        ],
        "summary": "Render a page, page items JSON or a raw file",
        "parameters": [
          {
            "name": "path",
            "in": "path",
            "required": true,
            "description": "Resource path relative to uploads (transliterated; nested segments allowed)",
            "schema": {
              "type": "string"
            }
          },
          {
            "name": "api",
            "in": "query",
            "required": false,
            "description": "Return page items JSON (presence flag)",
            "schema": {
              "type": "boolean"
            }
          },
          {
            "name": "static",
            "in": "query",
            "required": false,
            "description": "Serve the raw file instead of the rendered page (presence flag)",
            "schema": {
              "type": "boolean"
            }
          },
          {
            "name": "width",
            "in": "query",
            "required": false,
            "description": "Target image width for resize (requires static)",
            "schema": {
              "type": "integer"
            }
          },
          {
            "name": "height",
            "in": "query",
            "required": false,
            "description": "Target image height for resize (requires static)",
            "schema": {
              "type": "integer"
            }
          }
        ],
        "responses": {
          "200": {
            "description": "Page items JSON when api is present; HTML page or raw/resized file otherwise",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiPageItems"
                }
              }
            }
          },
          "404": {
            "description": "JSON error when api is present; HTML 404 page otherwise",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiError"
                }
              }
            }
          },
          "500": {
            "description": "Internal server error (HTML page for page render errors)",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/backup/{group}": {
      "get": {
        "summary": "Download a backup group archive",
        "description": "Streams a zip archive for uploads, keys, data, private, extensions, logs or all. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset or the group is unknown.",
        "tags": [
          "admin"
        ],
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "parameters": [
          {
            "name": "group",
            "in": "path",
            "required": true,
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "description": "Zip archive",
            "content": {
              "application/zip": {
                "schema": {
                  "type": "string",
                  "format": "binary"
                }
              }
            }
          },
          "401": {
            "description": "unauthorized",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "404": {
            "description": "not found",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "405": {
            "description": "method not allowed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "413": {
            "description": "limit exceeded",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "429": {
            "description": "another backup is already running",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          },
          "500": {
            "description": "backup failed",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    },
    "/openapi.json": {
      "get": {
        "summary": "Merged OpenAPI 3.1 document",
        "description": "Returns the gateway OpenAPI 3.1 document merged with operations of active server modules.",
        "tags": [
          "api"
        ],
        "responses": {
          "200": {
            "description": "OpenAPI 3.1 document",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object"
                }
              }
            }
          },
          "404": {
            "description": "feature unavailable",
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "gateway.apiError": {
        "type": "object",
        "properties": {
          "error": {
            "type": "string"
          }
        }
      },
      "gateway.apiItem": {
        "type": "object",
        "properties": {
          "badge": {
            "type": "string"
          },
          "cover": {
            "type": "string"
          },
          "coverIsVideo": {
            "type": "boolean"
          },
          "description": {
            "type": "string"
          },
          "dividerBefore": {
            "type": "boolean"
          },
          "expanded": {
            "type": "boolean"
          },
          "gitFailed": {
            "type": "boolean"
          },
          "id": {
            "type": "string"
          },
          "isDir": {
            "type": "boolean"
          },
          "isGit": {
            "type": "boolean"
          },
          "path": {
            "type": "string"
          },
          "title": {
            "type": "string"
          }
        }
      },
      "gateway.apiPage": {
        "type": "object",
        "properties": {
          "cover": {
            "type": "string"
          },
          "description": {
            "type": "string"
          },
          "gitFailed": {
            "type": "boolean"
          },
          "isGit": {
            "type": "boolean"
          },
          "title": {
            "type": "string"
          }
        }
      },
      "gateway.apiPageItems": {
        "type": "object",
        "properties": {
          "demotedResources": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            }
          },
          "hiddenResources": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            }
          },
          "page": {
            "$ref": "#/components/schemas/gateway.apiPage"
          },
          "resources": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            }
          },
          "sections": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.apiSection"
            }
          }
        }
      },
      "gateway.apiSection": {
        "type": "object",
        "properties": {
          "demoted": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            }
          },
          "label": {
            "type": "string"
          },
          "resources": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            }
          },
          "slug": {
            "type": "string"
          }
        }
      },
      "gateway.extensionConfigPatch": {
        "type": "object",
        "properties": {
          "allowlist": {
            "type": "array",
            "items": {
              "type": "string"
            }
          },
          "enabled": {
            "type": "boolean"
          },
          "params": {
            "type": "object",
            "additionalProperties": {}
          },
          "trusted": {
            "type": "boolean"
          }
        }
      },
      "gateway.extensionInstallRequest": {
        "type": "object",
        "properties": {
          "location": {
            "type": "string"
          },
          "path": {
            "type": "string"
          },
          "pin": {
            "type": "string"
          },
          "sourceKind": {
            "type": "string"
          }
        }
      },
      "gateway.extensionParamStatus": {
        "type": "object",
        "properties": {
          "default": {},
          "description": {
            "type": "string"
          },
          "effective": {},
          "hasDefault": {
            "type": "boolean"
          },
          "hasEffective": {
            "type": "boolean"
          },
          "hasValue": {
            "type": "boolean"
          },
          "name": {
            "type": "string"
          },
          "required": {
            "type": "boolean"
          },
          "type": {
            "type": "string"
          },
          "value": {}
        }
      },
      "gateway.extensionRevision": {
        "type": "object",
        "properties": {
          "committedAt": {
            "type": "string"
          },
          "contentHash": {
            "type": "string"
          },
          "installedAt": {
            "type": "string"
          },
          "location": {
            "type": "string"
          },
          "pin": {
            "type": "string"
          },
          "source": {
            "type": "string"
          },
          "sourceKind": {
            "type": "string"
          }
        }
      },
      "gateway.extensionScope": {
        "type": "object",
        "properties": {
          "children": {
            "type": "boolean"
          }
        }
      },
      "gateway.extensionStatus": {
        "type": "object",
        "properties": {
          "apiVersion": {
            "type": "integer"
          },
          "description": {
            "type": "string"
          },
          "enabled": {
            "type": "boolean"
          },
          "error": {
            "type": "string"
          },
          "events": {
            "type": "array",
            "items": {
              "type": "string"
            }
          },
          "httpAllowlist": {
            "type": "array",
            "items": {
              "type": "string"
            }
          },
          "name": {
            "type": "string"
          },
          "params": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.extensionParamStatus"
            }
          },
          "path": {
            "type": "string"
          },
          "permissions": {
            "type": "array",
            "items": {
              "type": "string"
            }
          },
          "revision": {
            "$ref": "#/components/schemas/gateway.extensionRevision"
          },
          "scope": {
            "$ref": "#/components/schemas/gateway.extensionScope"
          },
          "trusted": {
            "type": "boolean"
          },
          "type": {
            "type": "string"
          },
          "version": {
            "type": "string"
          }
        }
      },
      "gateway.backupGroup": {
        "type": "object",
        "properties": {
          "name": {
            "type": "string"
          },
          "description": {
            "type": "string"
          },
          "available": {
            "type": "boolean"
          },
          "file_count": {
            "type": "integer"
          },
          "size_bytes": {
            "type": "integer"
          },
          "last_modified": {
            "type": "string"
          }
        },
        "required": [
          "name",
          "description",
          "available",
          "file_count",
          "size_bytes"
        ]
      },
      "gateway.backupIndex": {
        "type": "object",
        "properties": {
          "groups": {
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/gateway.backupGroup"
            }
          }
        },
        "required": [
          "groups"
        ]
      }
    },
    "securitySchemes": {
      "BearerAuth": {
        "type": "apiKey",
        "in": "header",
        "name": "Authorization",
        "description": "Bearer token from the ADMIN_TOKEN environment variable: \"Bearer <token>\"."
      }
    }
  }
}
`
