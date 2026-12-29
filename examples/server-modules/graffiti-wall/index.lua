-- OWO
-- Public graffiti wall: notes are stored in the module database and exposed
-- through /graffiti-wall/notes routes. Works without the admin panel.
local notes = owo.db.table("notes")

local function max_length()
  local value = owo.config.get("max_length")
  if type(value) == "number" then
    return value
  end
  return 200
end

local function validate_text(body)
  if type(body) ~= "table" or type(body.text) ~= "string" then
    return nil, "text is required"
  end
  if string.len(body.text) < 1 then
    return nil, "text is required"
  end
  if string.len(body.text) > max_length() then
    return nil, "text is too long"
  end
  return body.text, nil
end

local note_schema = {
  type = "object",
  properties = {
    id = { type = "string" },
    text = { type = "string" },
    created_at = { type = "string" },
  },
  required = { "id", "text", "created_at" },
  additionalProperties = true,
}

local error_schema = {
  type = "object",
  properties = { error = { type = "string" } },
  required = { "error" },
  additionalProperties = false,
}

owo.route{
  method = "GET",
  path = "/notes",
  summary = "List graffiti notes",
  tags = { "graffiti-wall" },
  responses = {
    [200] = {
      description = "Notes",
      schema = { type = "array", items = note_schema },
    },
  },
  handler = function(req)
    return notes.list()
  end,
}

owo.route{
  method = "POST",
  path = "/notes",
  summary = "Create a graffiti note",
  tags = { "graffiti-wall" },
  body = {
    type = "object",
    properties = { text = { type = "string", minLength = 1 } },
    required = { "text" },
    additionalProperties = false,
  },
  responses = {
    [200] = { description = "Created note", schema = note_schema },
    [400] = { description = "Invalid note", schema = error_schema },
  },
  handler = function(req)
    local text, err = validate_text(req.body)
    if not text then
      return owo.error(400, err)
    end
    owo.log("info", "create note")
    return notes.insert({ text = text })
  end,
}

owo.route{
  method = "GET",
  path = "/notes/{id}",
  summary = "Get a graffiti note",
  tags = { "graffiti-wall" },
  params = {
    id = { type = "string", required = true, description = "Note id" },
  },
  responses = {
    [200] = { description = "Note", schema = note_schema },
    [404] = { description = "Not found", schema = error_schema },
  },
  handler = function(req)
    local row = notes.get(req.params.id)
    if not row then
      return owo.error(404, "not found")
    end
    return row
  end,
}

owo.route{
  method = "PUT",
  path = "/notes/{id}",
  summary = "Update a graffiti note",
  tags = { "graffiti-wall" },
  params = {
    id = { type = "string", required = true, description = "Note id" },
  },
  body = {
    type = "object",
    properties = { text = { type = "string", minLength = 1 } },
    required = { "text" },
    additionalProperties = false,
  },
  responses = {
    [200] = { description = "Updated note", schema = note_schema },
    [400] = { description = "Invalid note", schema = error_schema },
    [404] = { description = "Not found", schema = error_schema },
  },
  handler = function(req)
    local text, err = validate_text(req.body)
    if not text then
      return owo.error(400, err)
    end
    local row = notes.update(req.params.id, { text = text })
    if not row then
      return owo.error(404, "not found")
    end
    return row
  end,
}

owo.route{
  method = "DELETE",
  path = "/notes/{id}",
  summary = "Delete a graffiti note",
  tags = { "graffiti-wall" },
  params = {
    id = { type = "string", required = true, description = "Note id" },
  },
  responses = {
    [200] = {
      description = "Delete result",
      schema = {
        type = "object",
        properties = { deleted = { type = "boolean" } },
        required = { "deleted" },
        additionalProperties = false,
      },
    },
  },
  handler = function(req)
    return { deleted = notes.delete(req.params.id) }
  end,
}
