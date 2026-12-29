package openapi31

// gatewaySpecJSON is the declarative OpenAPI 3.1 gateway specification source.
var gatewaySpecJSON = `{
  "components": {
    "schemas": {
      "gateway.apiError": {
        "properties": {
          "error": {
            "type": "string"
          }
        },
        "type": "object"
      },
      "gateway.apiItem": {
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
        },
        "type": "object"
      },
      "gateway.apiPage": {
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
        },
        "type": "object"
      },
      "gateway.apiPageItems": {
        "properties": {
          "demotedResources": {
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            },
            "type": "array"
          },
          "hiddenResources": {
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            },
            "type": "array"
          },
          "page": {
            "$ref": "#/components/schemas/gateway.apiPage"
          },
          "resources": {
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            },
            "type": "array"
          },
          "sections": {
            "items": {
              "$ref": "#/components/schemas/gateway.apiSection"
            },
            "type": "array"
          }
        },
        "type": "object"
      },
      "gateway.apiSection": {
        "properties": {
          "demoted": {
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            },
            "type": "array"
          },
          "label": {
            "type": "string"
          },
          "resources": {
            "items": {
              "$ref": "#/components/schemas/gateway.apiItem"
            },
            "type": "array"
          },
          "slug": {
            "type": "string"
          }
        },
        "type": "object"
      },
      "gateway.backupGroup": {
        "properties": {
          "available": {
            "type": "boolean"
          },
          "description": {
            "type": "string"
          },
          "file_count": {
            "type": "integer"
          },
          "last_modified": {
            "type": "string"
          },
          "name": {
            "type": "string"
          },
          "size_bytes": {
            "type": "integer"
          }
        },
        "required": [
          "name",
          "description",
          "available",
          "file_count",
          "size_bytes"
        ],
        "type": "object"
      },
      "gateway.backupIndex": {
        "properties": {
          "groups": {
            "items": {
              "$ref": "#/components/schemas/gateway.backupGroup"
            },
            "type": "array"
          }
        },
        "required": [
          "groups"
        ],
        "type": "object"
      },
      "gateway.extensionCatalogEntry": {
        "properties": {
          "apiVersion": {
            "type": "integer"
          },
          "description": {
            "type": "string"
          },
          "error": {
            "type": "string"
          },
          "name": {
            "type": "string"
          },
          "path": {
            "type": "string"
          },
          "type": {
            "type": "string"
          },
          "version": {
            "type": "string"
          }
        },
        "type": "object"
      },
      "gateway.extensionConfigPatch": {
        "properties": {
          "allowlist": {
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "enabled": {
            "type": "boolean"
          },
          "params": {
            "additionalProperties": {},
            "type": "object"
          },
          "trusted": {
            "type": "boolean"
          }
        },
        "type": "object"
      },
      "gateway.extensionInstallRequest": {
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
        },
        "type": "object"
      },
      "gateway.extensionParamStatus": {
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
        },
        "type": "object"
      },
      "gateway.extensionRevision": {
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
        },
        "type": "object"
      },
      "gateway.extensionScope": {
        "properties": {
          "children": {
            "type": "boolean"
          }
        },
        "type": "object"
      },
      "gateway.extensionStatus": {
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
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "httpAllowlist": {
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "name": {
            "type": "string"
          },
          "params": {
            "items": {
              "$ref": "#/components/schemas/gateway.extensionParamStatus"
            },
            "type": "array"
          },
          "path": {
            "type": "string"
          },
          "permissions": {
            "items": {
              "type": "string"
            },
            "type": "array"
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
        },
        "type": "object"
      }
    },
    "securitySchemes": {
      "BearerAuth": {
        "description": "Bearer token from the ADMIN_TOKEN environment variable: \"Bearer <token>\".",
        "in": "header",
        "name": "Authorization",
        "type": "apiKey"
      }
    }
  },
  "info": {
    "contact": {},
    "description": "File-based portfolio web server HTTP API.\nThe server renders HTML pages from files in PUBLIC_DIR; the same routes expose a JSON page-items API (?api), raw files (?static), image resizing, SEO routes (/robots.txt, /sitemap.xml) and token-protected admin routes (/backup, /cache/clear).",
    "title": "owo",
    "version": "dev"
  },
  "openapi": "3.1.0",
  "paths": {
    "/": {
      "get": {
        "description": "Same handler as GET /{path} with the empty path: renders the uploads root HTML page, page items JSON with api, or the raw/resized file with static. Only GET is documented; the handler does not reject other methods.",
        "parameters": [
          {
            "description": "Return page items JSON (presence flag)",
            "in": "query",
            "name": "api",
            "required": false,
            "schema": {
              "type": "boolean"
            }
          },
          {
            "description": "Serve a raw file from uploads root (presence flag)",
            "in": "query",
            "name": "static",
            "required": false,
            "schema": {
              "type": "boolean"
            }
          },
          {
            "description": "Target image width for resize (requires static)",
            "in": "query",
            "name": "width",
            "required": false,
            "schema": {
              "type": "integer"
            }
          },
          {
            "description": "Target image height for resize (requires static)",
            "in": "query",
            "name": "height",
            "required": false,
            "schema": {
              "type": "integer"
            }
          }
        ],
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiPageItems"
                }
              }
            },
            "description": "Page items JSON when api is present; HTML page or raw/resized file otherwise"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiError"
                }
              }
            },
            "description": "JSON error when api is present; HTML 404 page otherwise"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "Internal server error (HTML page for page render errors)"
          }
        },
        "summary": "Render the uploads root page",
        "tags": [
          "pages"
        ]
      }
    },
    "/admin/extensions": {
      "get": {
        "description": "Lists extensions discovered in uploads. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset or gateway.extensions is inactive.",
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "items": {
                    "$ref": "#/components/schemas/gateway.extensionStatus"
                  },
                  "type": "array"
                }
              }
            },
            "description": "OK"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "internal error"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "List extensions",
        "tags": [
          "admin"
        ]
      }
    },
    "/admin/extensions/catalog": {
      "get": {
        "description": "Lists extensions available in the native or community catalog at the requested pin. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset, gateway.extensions is inactive, or gateway.script-library is inactive.",
        "parameters": [
          {
            "description": "catalog source (native or community)",
            "in": "query",
            "name": "source",
            "required": true,
            "schema": {
              "type": "string"
            }
          },
          {
            "description": "tag or commit pin",
            "in": "query",
            "name": "pin",
            "required": true,
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "items": {
                    "$ref": "#/components/schemas/gateway.extensionCatalogEntry"
                  },
                  "type": "array"
                }
              }
            },
            "description": "OK"
          },
          "400": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "invalid request"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "413": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "limit exceeded"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "internal error"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "List catalog extensions",
        "tags": [
          "admin"
        ]
      }
    },
    "/admin/extensions/install": {
      "post": {
        "description": "Installs a local uploads-relative source directory or native/community catalog extension (with pin) into the target path. Requires Authorization: Bearer <ADMIN_TOKEN>.",
        "requestBody": {
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/gateway.extensionInstallRequest"
              }
            }
          },
          "description": "install request",
          "required": true
        },
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            },
            "description": "OK"
          },
          "400": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "invalid manifest or request"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "409": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "target already exists"
          },
          "413": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "limit exceeded"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "internal error"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "Install an extension",
        "tags": [
          "admin"
        ]
      }
    },
    "/admin/extensions/item/{path}": {
      "get": {
        "description": "Returns one extension status by uploads-relative path. Path segments are URL-escaped.",
        "parameters": [
          {
            "description": "uploads-relative extension path",
            "in": "path",
            "name": "path",
            "required": true,
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            },
            "description": "OK"
          },
          "400": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "invalid path"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "internal error"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "Get extension status",
        "tags": [
          "admin"
        ]
      },
      "patch": {
        "description": "Applies enabled/trusted/allowlist/params changes. Missing fields stay unchanged; allowlist [] clears; params.<name> null resets to default; params and allowlist null are rejected.",
        "parameters": [
          {
            "description": "uploads-relative extension path",
            "in": "path",
            "name": "path",
            "required": true,
            "schema": {
              "type": "string"
            }
          }
        ],
        "requestBody": {
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/gateway.extensionConfigPatch"
              }
            }
          },
          "description": "owner config patch",
          "required": true
        },
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            },
            "description": "OK"
          },
          "400": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "invalid request or patch"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "internal error"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "Update extension owner config",
        "tags": [
          "admin"
        ]
      }
    },
    "/admin/extensions/update": {
      "post": {
        "description": "Updates an existing extension from a local uploads-relative source or native/community catalog extension with a pin while preserving owner config.",
        "requestBody": {
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/gateway.extensionInstallRequest"
              }
            }
          },
          "description": "update request",
          "required": true
        },
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.extensionStatus"
                }
              }
            },
            "description": "OK"
          },
          "400": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "invalid manifest or request"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "413": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "limit exceeded"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "internal error"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "Update an extension",
        "tags": [
          "admin"
        ]
      }
    },
    "/assets/{path}": {
      "get": {
        "description": "Serves application static files from STATIC_DIR under /assets/ without a page render. Symlinks resolving outside the static root are rejected with 404. Only GET is documented; the handler does not reject other methods.",
        "parameters": [
          {
            "description": "Static file path under /assets/",
            "in": "path",
            "name": "path",
            "required": true,
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "content": {
              "application/zip": {
                "schema": {
                  "format": "binary",
                  "type": "string"
                }
              }
            },
            "description": "Static file"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          }
        },
        "summary": "Serve a static file",
        "tags": [
          "static"
        ]
      }
    },
    "/backup": {
      "get": {
        "description": "Returns the backup group index. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset.",
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.backupIndex"
                }
              }
            },
            "description": "Backup group index"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "backup failed"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "List backup groups",
        "tags": [
          "admin"
        ]
      }
    },
    "/backup/{group}": {
      "get": {
        "description": "Streams a zip archive for uploads, keys, data, private, extensions, logs or all. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset or the group is unknown.",
        "parameters": [
          {
            "in": "path",
            "name": "group",
            "required": true,
            "schema": {
              "type": "string"
            }
          }
        ],
        "responses": {
          "200": {
            "content": {
              "application/zip": {
                "schema": {
                  "format": "binary",
                  "type": "string"
                }
              }
            },
            "description": "Zip archive"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "413": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "limit exceeded"
          },
          "429": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "another backup is already running"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "backup failed"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "Download a backup group archive",
        "tags": [
          "admin"
        ]
      }
    },
    "/cache/clear": {
      "post": {
        "description": "Clears and recreates the image resize cache directory. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset.",
        "responses": {
          "204": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "cache cleared"
          },
          "401": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "unauthorized"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "not found (ADMIN_TOKEN is unset)"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "cache clear failed"
          }
        },
        "security": [
          {
            "BearerAuth": []
          }
        ],
        "summary": "Clear the image cache",
        "tags": [
          "admin"
        ]
      }
    },
    "/openapi.json": {
      "get": {
        "description": "Returns the gateway OpenAPI 3.1 document merged with operations of active server modules.",
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "object"
                }
              }
            },
            "description": "OpenAPI 3.1 document"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "feature unavailable"
          }
        },
        "summary": "Merged OpenAPI 3.1 document",
        "tags": [
          "api"
        ]
      }
    },
    "/robots.txt": {
      "get": {
        "description": "Allows crawling and points to /sitemap.xml. Only GET and HEAD are allowed; other methods return 405.",
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "robots.txt contents"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          }
        },
        "summary": "Serve robots.txt",
        "tags": [
          "seo"
        ]
      }
    },
    "/sitemap.xml": {
      "get": {
        "description": "Returns a sitemap of visible pages with transliterated URLs. Skips dot-hidden resources, does not recurse into directory symlinks, and caps output at 50000 URLs. Only GET and HEAD are allowed; other methods return 405.",
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "sitemap XML"
          },
          "405": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "method not allowed"
          }
        },
        "summary": "Serve sitemap.xml",
        "tags": [
          "seo"
        ]
      }
    },
    "/{path}": {
      "get": {
        "description": "Renders the owo HTML page for the resource at path. When the api query parameter is present, returns the page metadata and resource groups as JSON. When the static query parameter is present, serves the raw file from uploads instead (static takes precedence over api). With static plus width and/or height, images are resized (images only; video requests return the original file). The empty path is the uploads root (/). The path may contain nested segments (shown without slashes in this path template); only GET is documented, and the handler does not reject other methods.",
        "parameters": [
          {
            "description": "Resource path relative to uploads (transliterated; nested segments allowed)",
            "in": "path",
            "name": "path",
            "required": true,
            "schema": {
              "type": "string"
            }
          },
          {
            "description": "Return page items JSON (presence flag)",
            "in": "query",
            "name": "api",
            "required": false,
            "schema": {
              "type": "boolean"
            }
          },
          {
            "description": "Serve the raw file instead of the rendered page (presence flag)",
            "in": "query",
            "name": "static",
            "required": false,
            "schema": {
              "type": "boolean"
            }
          },
          {
            "description": "Target image width for resize (requires static)",
            "in": "query",
            "name": "width",
            "required": false,
            "schema": {
              "type": "integer"
            }
          },
          {
            "description": "Target image height for resize (requires static)",
            "in": "query",
            "name": "height",
            "required": false,
            "schema": {
              "type": "integer"
            }
          }
        ],
        "responses": {
          "200": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiPageItems"
                }
              }
            },
            "description": "Page items JSON when api is present; HTML page or raw/resized file otherwise"
          },
          "404": {
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/gateway.apiError"
                }
              }
            },
            "description": "JSON error when api is present; HTML 404 page otherwise"
          },
          "500": {
            "content": {
              "application/json": {
                "schema": {
                  "type": "string"
                }
              }
            },
            "description": "Internal server error (HTML page for page render errors)"
          }
        },
        "summary": "Render a page, page items JSON or a raw file",
        "tags": [
          "pages"
        ]
      }
    }
  }
}`
