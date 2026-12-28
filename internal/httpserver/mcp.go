package httpserver

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// instructions explains the Lynx data model, which tool descriptions alone leave implicit.
const instructions = `IoT Open Lynx has three kinds of objects:
- installation: a site, such as a home or building. It owns devices and functions.
- device: a physical unit, such as a room sensor or a wall plug.
- function: something a device measures or controls, that is, the IoT data.

Quick start:
1. iot_list_installations to get installation IDs.
2. iot_search_objects with installation_id and a query, such as bedroom or temperature, to find devices and functions. Omit query to list all of them.
3. iot_get_current_values with the function IDs for the latest values. Tell the user the formatted value.

Use only IDs from tool results; never guess them.

Details:

A room sensor (device) has functions such as temperature, humidity, and TVOC, and a wall plug has power and an on/off switch. A function can belong to a device through meta.device_id but can also be unlinked. When users ask about sensors or units, they mean devices; answer with the devices and what each one measures. When users ask for a value, such as the temperature, read it from a function.

On a device or function, type is its Lynx model type, for example zwave or temp. In search results, type is the kind of object (installation, device, or function) and model_type is the Lynx model type.

Every object has metadata (meta, or metadata in search results): key-value pairs where both keys and values are strings. Each customer chooses their own metadata keys, so keys differ between installations. Never assume a key exists; read the metadata in the results. Values are often in the customer's language rather than English, so search with words in that language.

A few metadata keys have a fixed meaning but are not required:
- name: the display name.
- device_id: on a function, the ID of the device it belongs to.
- topic_read (or topic_read_<channel>): on a function, the topic where it reports its value.
- topic_write (or topic_write_<channel>): on a function, the topic used to control it.
- state_<name>, min, max: on a function, the allowed values when controlling the function.
- unit: on a function, the unit of the value.
- format: on a function, a C-type format string to format the value. Can already include the unit.

Descriptive metadata, such as a room or location, is often set on the device and not on its functions. A function belongs to the place its device is in.

Searching: a query matches anywhere in names and metadata values; add '*' yourself only for other patterns, such as bed* for a prefix. Omit installation_id to search all accessible installations at once. Use the metadata filter only when you already know the key.

Reading and controlling:
- If you found a device, get its functions with iot_get_object (type function).
- iot_get_history returns older values, grouped in one series per topic.
- formatted in history and status includes the unit or the state name, such as on or off. time is in UTC, and age_seconds tells how old the latest value is.
- Read a function with iot_get_object to see all its metadata before calling iot_control_function.`

// version is set at build time with -ldflags "-X lynx-mcp/internal/httpserver.version=...".
var version = "dev"

func mcpHandlers(s serviceProvider, stateless bool) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "lynx-mcp",
		Version: version,
	}, &mcp.ServerOptions{Instructions: instructions})

	listInstallationsTool, listInstallationsHandler := newListInstallationsTool(s)
	mcp.AddTool(server, listInstallationsTool, listInstallationsHandler)

	searchObjectsTool, searchObjectsHandler := newSearchObjectsTool(s)
	mcp.AddTool(server, searchObjectsTool, searchObjectsHandler)

	getObjectTool, getObjectHandler := newGetObjectTool(s)
	mcp.AddTool(server, getObjectTool, getObjectHandler)

	listSchedulesTool, listSchedulesHandler := newListSchedulesTool(s)
	mcp.AddTool(server, listSchedulesTool, listSchedulesHandler)

	listAutomationsTool, listAutomationsHandler := newListAutomationsTool(s)
	mcp.AddTool(server, listAutomationsTool, listAutomationsHandler)

	controlFunctionTool, controlFunctionHandler := newControlFunctionTool(s)
	mcp.AddTool(server, controlFunctionTool, controlFunctionHandler)

	getHistoryTool, getHistoryHandler := newGetHistoryTool(s)
	mcp.AddTool(server, getHistoryTool, getHistoryHandler)

	getCurrentValuesTool, getCurrentValuesHandler := newGetCurrentValuesTool(s)
	mcp.AddTool(server, getCurrentValuesTool, getCurrentValuesHandler)

	getUserTool, getUserHandler := newGetUserTool(s)
	mcp.AddTool(server, getUserTool, getUserHandler)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		JSONResponse: true,
		Stateless:    stateless,
	})
}
