-- OWO
-- Public comments for the "Meeting with the goddess of flowers 2" project,
-- served through /flowers-comments/comments. Works without the admin panel.
local comments = owo.db.table("comments")

local function max_length()
  local value = owo.config.get("max_length")
  if type(value) == "number" then
    return value
  end
  return 500
end

local comment_schema = {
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
  path = "/comments",
  summary = "List project comments",
  tags = { "flowers-comments" },
  responses = {
    [200] = {
      description = "Comments",
      schema = { type = "array", items = comment_schema },
    },
  },
  handler = function(req)
    return comments.list()
  end,
}

owo.route{
  method = "POST",
  path = "/comments",
  summary = "Leave a comment",
  tags = { "flowers-comments" },
  body = {
    type = "object",
    properties = { text = { type = "string", minLength = 1 } },
    required = { "text" },
    additionalProperties = false,
  },
  responses = {
    [200] = { description = "Created comment", schema = comment_schema },
    [400] = { description = "Invalid comment", schema = error_schema },
  },
  handler = function(req)
    if type(req.body) ~= "table" or type(req.body.text) ~= "string" then
      return owo.error(400, "text is required")
    end
    local text = req.body.text
    if string.len(text) < 1 then
      return owo.error(400, "text is required")
    end
    if string.len(text) > max_length() then
      return owo.error(400, "text is too long")
    end
    owo.log("info", "create comment")
    return comments.insert({ text = text })
  end,
}
