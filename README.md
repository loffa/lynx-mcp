# Lynx-MCP

An MCP (Model Context Protocol) server for IoT Open Lynx. It lets MCP clients search
installations, devices, and functions; read current and historical values; inspect
schedules and automations; and optionally control functions.

The server exposes MCP over Streamable HTTP at `/mcp`. It uses the Lynx HTTP APIs
for both queries and control commands.

## Requirements

- Go 1.27.2 or newer, as specified in [go.mod](go.mod).
- Network access to your Lynx API.
- In API-key mode, a Lynx API key.
- In OAuth 2.0 mode, a compatible Lynx authorization server and a registered MCP client.
- An MCP client that supports Streamable HTTP.

## Quick start

From the repository root, copy the example configuration:

```sh
cp config.example.yaml lynx-mcp.yaml
```

Edit `lynx-mcp.yaml`:

- Replace `lynx.api_key` with your API key.
- Check `lynx.api_base` for your Lynx environment.
- For local use, set `http.listen` to `"127.0.0.1:8080"`.

Start the server:

```sh
go run . -config ./lynx-mcp.yaml
```

Alternatively, build and run a binary:

```sh
go build -o lynx-mcp .
./lynx-mcp -config ./lynx-mcp.yaml
```

The MCP endpoint is now available at `http://127.0.0.1:8080/mcp`. Control is disabled
in the example configuration. Stop the server with Ctrl+C; SIGTERM also triggers
graceful shutdown.

### Running with Docker

The [Dockerfile](Dockerfile) builds a static binary into a distroless image that runs
as a non-root user (UID 65532). [docker-compose.yaml](docker-compose.yaml) runs it with
`./lynx-mcp.yaml` mounted read-only at `/etc/iot-open/lynx-mcp.yaml`.

In `lynx-mcp.yaml`, set `http.listen` to `":8080"`. An address such as
`127.0.0.1:8080` would only be reachable from inside the container. The container
user must be able to read the file, so do not restrict it to your own user with
`chmod 600`.

```sh
docker compose up -d --build
docker compose logs -f
```

Compose publishes the port on `127.0.0.1:8080` only. Set `LYNX_MCP_PORT` to use
another host port. For access from other machines, put a reverse proxy with TLS in
front of it, and with OAuth 2.0 set `oauth2.resource` to the public URL.
Restart the container after changing the config: `docker compose restart`.

Without Compose:

```sh
docker build -t lynx-mcp .
docker run --rm -p 127.0.0.1:8080:8080 \
  -v "$PWD/lynx-mcp.yaml:/etc/iot-open/lynx-mcp.yaml:ro" lynx-mcp
```

## Configuration

[config.example.yaml](config.example.yaml) contains a complete starting configuration:

These are example values, not automatically applied defaults. The server validates
the configuration before connecting to Lynx. The example explicitly lists OAuth
scopes; remove or edit that list if you want to use different scopes or the
application defaults.

| Setting | Purpose |
| --- | --- |
| `permissions.allow_control` | Allows the control tool to publish MQTT commands through the Lynx API. Omitted or `false` disables control. |
| `http.listen` | HTTP listening address. `:8080` listens on all interfaces; `127.0.0.1:8080` limits access to the local machine. |
| `http.read_timeout` | Maximum time to read a complete request. |
| `http.read_header_timeout` | Maximum time to read request headers. |
| `http.write_timeout` | Maximum time to write a response. Must be at least `30s`, the Lynx HTTP request timeout. |
| `http.idle_timeout` | Maximum time an idle HTTP connection stays open. |
| `http.shutdown_timeout` | Time allowed for graceful HTTP shutdown. |
| `http.stateless` | Serves MCP without sessions: each POST is handled on its own, with no `Mcp-Session-Id`, and `GET` and `DELETE` return `405`. Defaults to `true`, because ChatGPT stops after `initialize` when the server uses sessions. Set `false` to use sessions. |
| `lynx.api_base` | Absolute HTTP or HTTPS base URL for the Lynx API. |
| `lynx.api_key` | API key used by the server to authenticate with Lynx. Must be empty when `oauth2.enabled` is `true`. |
| `oauth2.enabled` | Requires each MCP client to sign in with Lynx using OAuth 2.0 instead of using `lynx.api_key`. |
| `oauth2.resource` | Public URL of the MCP endpoint, as clients connect to it. |
| `oauth2.authorization_server` | Issuer URL of the Lynx OAuth 2.0 authorization server. |
| `oauth2.scopes` | Scopes that clients should request, published in the protected resource metadata and the `401` challenge. Defaults to the read scopes the tools need, plus `mqtt:publish` when control is allowed. |

All HTTP timeout values must be positive durations, such as `5s` or `1m`.

Earlier versions connected to the MQTT broker and had `lynx.mqtt` settings. They are
no longer used; the server logs a warning until you remove them.

Pass a configuration path with `-config` or its shorthand `-c`:

```sh
./lynx-mcp -c /path/to/lynx-mcp.yaml
```

Without either flag, the server searches for `lynx-mcp.yaml` in the current
directory first, then in `/etc/iot-open`. Configuration is loaded at startup; restart
the server after changing it.

## Connecting an MCP client

Add a server connection in your MCP client with these settings:

| Field | Value for local use |
| --- | --- |
| Name | `lynx-mcp` |
| Transport | Streamable HTTP |
| URL | `http://127.0.0.1:8080/mcp` |

Use the server's reachable address when connecting from another machine. The client
connects to an already running server. In API-key mode, the Lynx key belongs in the
server's YAML configuration. In OAuth 2.0 mode, the client signs in with Lynx.

After connecting, the client can discover the tools and their input schemas. For
example, ask it to find temperature functions, retrieve their latest values, or
inspect the schedules in an installation.

## Available tools

| Tool | Purpose | Main inputs |
| --- | --- | --- |
| `iot_list_installations` | List the installations the caller can access, with ID, name, time zone, and organization. | None. |
| `iot_search_objects` | Search accessible installations, devices, and functions, or list devices and functions in one installation. | `query` or `installation_id`; optional `types`, `metadata`, `limit`, `offset`. |
| `iot_get_object` | Retrieve an object with its full installation and optional related objects. | `type`, `id`; `installation_id` required for devices and functions; optional `include_related`. |
| `iot_get_current_values` | Retrieve the latest known values for all configured topics on selected functions. | `installation_id`, nonempty `function_ids`. |
| `iot_get_history` | Retrieve historical values for selected functions or all installation topics. | `installation_id`; optional `function_ids`, `from`, `to`, `limit`, `aggregation_method`, `aggregation_interval`. |
| `iot_list_schedules` | Inspect schedule definitions and functions sharing their target topics. | `installation_id`; optional `function_ids`, `topics`, `active`, `executor`, `limit`, `offset`. |
| `iot_list_automations` | Inspect configured EdgeApp instances, saved configuration, and app details. | `installation_id`; optional `instance_id`, `app_id`, `include_config_options`, `limit`, `offset`. |
| `iot_control_function` | Submit numeric values to a function's configured writable MQTT topics. | `installation_id`, `function_id`, `writes`; requires control permission. |
| `iot_get_user` | Retrieve a user by ID, for example from an installation's `users` list. | `id`; other users require the caller to have user list permission. |

Tool names use underscores, such as `iot_search_objects`, because local model
runtimes and OpenAI-compatible APIs reject dots in tool names. Earlier versions used
dotted names such as `iot.search_objects`; update clients and prompts that refer to
them.

### Finding and inspecting objects

Start with `iot_list_installations` to get installation IDs; it takes no arguments.

A `query` matches anywhere in names and metadata values: the server surrounds a
query without `*` with wildcards, so `bedroom` is sent to Lynx as `*bedroom*`. A
query that already contains `*`, such as `bed*`, is sent unchanged. Use
`query: "*"` to search all accessible objects. Filter entity categories with
`types`: `installation`, `device`, or `function`. Metadata filters accept string
values and support the `*` wildcard.

When supplying `installation_id`, results are limited to devices and functions in
that installation. With a `query`, the server runs the Lynx text search and keeps the
installation's matches, so metadata values such as a `location` are found too.
Without `query`, or with `"*"`, it lists all of the installation's devices and
functions. Search results distinguish the entity category (`type`) from the DeviceX
or FunctionX model type (`model_type`).

The server also sends MCP instructions that explain this data model and the
typical workflow. They open with a short quick start for smaller models, followed by
the details that larger models use.

Tool input schemas avoid top-level `anyOf`, `oneOf`, and `allOf`, which many local
model runtimes and OpenAI-compatible APIs reject. Rules such as "supply `query` or
`installation_id`" are checked by the server instead, and the error tells the model
what to call.

#### Smaller models

Some MCP clients hide tools behind their own search layer, such as `tool_search`,
`tool_describe`, and `tool_call`. Small models often fail to use that layer and
never reach the Lynx tools. If your client allows it, load this server's tools
directly; there are only nine of them.

For example, these are tool names and arguments to send through an MCP client:

```json
{
  "name": "iot_search_objects",
  "arguments": {
    "installation_id": 123,
    "types": ["function"],
    "metadata": {"name": "*temperature*"},
    "limit": 20
  }
}
```

Replace example IDs with IDs from your Lynx environment. To inspect a known function:

```json
{
  "name": "iot_get_object",
  "arguments": {
    "type": "function",
    "id": 456,
    "installation_id": 123
  }
}
```

Object retrieval includes related objects by default: a function's linked device,
or a device's linked function summaries. Set `include_related: false` to skip these
lookups. Optional relationship failures appear in `warnings`.

Search, schedule, and automation lists default to `limit: 100` and `offset: 0`,
with a maximum limit of 10,000.

### Current values and history

Current values are the latest known reports. Besides the raw `status`, each reported
topic has `formatted`, `time`, and `age_seconds`; a configured topic with no reported
value has `status: null` and none of these fields.

`formatted` uses the Lynx library's function metadata rules: `format_<topic>` (for
example `format_read`), then `format`, then the value with `unit`, then a matching
`state_*` name or its `text_*` label, and finally the number. Without a format
string, numeric values use six decimal places and a unit is appended directly,
for example `21.500000°C`. Invalid format strings may produce formatting errors in
the output. `time` is RFC 3339 in UTC.

History groups entries into `series`, one per topic, and lists the functions
configured with each topic and the key they use it with, such as `read`. Each entry has
`time` (RFC 3339, UTC), `value`, and `formatted`. The first function matching a
topic determines its formatting; when no function matches, the value is rendered as
a plain number without unnecessary trailing zeroes. History defaults to the last 24
hours and the 500 newest entries. Omit `function_ids`
or pass an empty list to retrieve all installation topics. History supports a limit
of up to 10,000 entries and RFC 3339 timestamps for `from` and `to`.

Supported aggregation methods are `count`, `first`, `last`, `avg`, `mean`, `spread`,
`max`, `min`, `sum`, `stddev`, `median`, `percentile(X)`, and `integral(X)`.
An optional `aggregation_interval` uses a positive Go duration such as `10m` or `1h`
and requires an aggregation method.

### Schedules and automations

Schedules can be filtered by functions, exact MQTT topics, active status, or executor.
Automations include saved EdgeApp configuration and, by default, the configuration
definition for the configured app version. Set `include_config_options: false` to
skip fetching that definition. Optional app enrichment failures appear in `warnings`.

These tools describe current configuration. They do not establish runtime health,
prove historical execution, or calculate schedule execution times.

## Permissions and security

By default, the server uses one configured Lynx API key for all MCP clients. Its HTTP
endpoint then does not implement client authentication or TLS. Bind to loopback for local use;
for shared access, put it behind an authenticated HTTPS reverse proxy and restrict
network access. Connected clients share the access granted by the configured key.

With `oauth2.enabled`, each client instead signs in with its own Lynx account, as
described in [Signing in with OAuth 2.0](#signing-in-with-oauth-20).

### Signing in with OAuth 2.0

In OAuth 2.0 mode, the server is a protected resource (RFC 9728) and Lynx is the
authorization server. An MCP client that calls `/mcp` without a valid token gets `401`
with a `WWW-Authenticate` header that points to `/.well-known/oauth-protected-resource/mcp`
and lists the scopes to request. The client then signs the user in with Lynx
(authorization code with PKCE) and sends the Lynx access token as
`Authorization: Bearer`. The server checks each token against the Lynx userinfo
endpoint, caches the result for one minute, and calls Lynx with the user's own token.
Lynx then decides what each user can see, limited to the scopes the user approved.

```yaml
lynx:
  api_base: "https://lynx.example.com"
  # api_key must be empty: every client uses its own token.
oauth2:
  enabled: true
  # Public URL of the MCP endpoint, as clients connect to it.
  resource: "https://mcp.example.com/mcp"
  # Issuer of the Lynx authorization server, usually the same as api_base.
  authorization_server: "https://lynx.example.com"
  # Optional. Without this setting, the server asks for the scopes below.
  scopes:
    - openid
    - offline_access
    - installation:read
    - device:read
    - log:read
    - schedule:read
    - edge:read
```

The default scopes cover every read tool. To look up users other than the signed-in user,
add `user:read`. Leave out a scope to keep its tools from reading that data; they then
return an error from Lynx. `offline_access` lets the client refresh its access token
without signing in again.

The server refuses to start if the scopes contain no Lynx API scope (one with a colon,
such as `device:read`) besides `mqtt:publish`, if they include any other `mqtt:*` scope,
or if only one of `mqtt:publish` and `permissions.allow_control` is set.

This mode needs a Lynx version with OAuth 2.0 API scopes and public clients. Lynx has no
dynamic client registration, so an administrator registers the MCP client in Lynx
(Admin → OAuth2 clients):

- Mark the client as public. It has no client secret and uses PKCE.
- Add the redirect URI the MCP client uses. For a loopback address such as
  `http://localhost/callback`, Lynx accepts any port, so leave the port out.
- Allow the scopes above, and `mqtt:publish` only if the server allows control.

Then give the client ID to the MCP client. For Claude Code:

```sh
claude mcp add --transport http --client-id <lynx-client-id> lynx https://mcp.example.com/mcp
```

Register `http://localhost/callback` as the redirect URI, then run `/mcp` in Claude Code
and choose Authenticate.

Limitations:

- Lynx tokens have no audience, so the server cannot check that a token was issued
  for it. Any valid Lynx access token is accepted, with the scopes it was issued with.
- Lynx search does not yet apply the token's scopes, so `iot_search_objects` can find
  objects the user can see even when a scope for them was left out.
- Lynx publishes its authorization server metadata at both
  `/.well-known/oauth-authorization-server` and `/.well-known/openid-configuration`.
  A reverse proxy in front of Lynx must route both paths to the API, or clients that
  look for the first one cannot find the sign-in endpoints.

### Enabling control

To allow commands that can change device state, set:

```yaml
permissions:
  allow_control: true
```

The control tool remains discoverable when control is disabled, but calls are
rejected.

The server publishes through the Lynx API (`POST /api/v2/mqtt/publish/{installation_id}`).
The API key, or the signed-in user in OAuth 2.0 mode, needs the `mqtt/publish/all` or
`mqtt/publish/assigned` permission for the installation; otherwise the write fails with
`403`.

In OAuth 2.0 mode, each user controls functions with their own token, which needs the
`mqtt:publish` scope. It is part of the default scopes when control is allowed; if you
set `oauth2.scopes` yourself, add it. The scope is a Lynx permission, so the token can
also publish directly on the Lynx MQTT broker, within the user's permissions.

Before writing, inspect the function with `iot_get_object` to identify its
`topic_write` or `topic_write_*` metadata keys and its declared states and bounds.
A control request uses metadata keys rather than raw MQTT topics:

```json
{
  "name": "iot_control_function",
  "arguments": {
    "installation_id": 123,
    "function_id": 456,
    "writes": [{"topic_key": "topic_write", "value": 1}]
  }
}
```

Use a value supported by the function's metadata. The server validates the entire
batch before publishing, including numeric constraints and distinct destination
topics. It submits writes in order with MQTT QoS 1 and retain disabled, stopping on
the first failure.

Lynx publishes only topics of at least 10 characters, counting the installation's
client-ID prefix. A shorter topic, such as `22/set/ab`, is rejected before anything is
published.

Results report each write as `submitted`, `failed`, or `not_attempted`. `submitted`
means that Lynx accepted the message. It does not confirm the resulting device state,
and delivery may be uncertain after a failure. Inspect partial results before deciding whether to retry.

## Development and troubleshooting

Run the tests and lint checks from the repository root:

```sh
go test ./...
golangci-lint run
```

Linting requires `golangci-lint` v2. If you change the Lynx client interfaces,
regenerate the test mocks with `go generate ./internal/service`.

- **Startup fails:** Check the configuration path and network access. In API-key
  mode, also check the API key. In OAuth 2.0 mode, check the resource and authorization server URLs.
- **Client cannot connect:** Check the listening address, port, and `/mcp` path,
  and use Streamable HTTP in the client.
- **Control is rejected:** Check `permissions.allow_control` and the function's
  writable topic metadata and value constraints.

## License

Released under the [MIT License](LICENSE).
