package shell

// The shell's own tools, over MCP, for whatever system the person lets use
// them: the shell's chat, an app's editor, and anything that speaks MCP and has
// the shell added as a server (/mcp), such as an agent runtime. None of it
// needs AI. With them a system reads what an app's page can use, and puts an
// app it made among the person's apps, where its icon shows on the shell's
// home. They say what ytre offers, never how an app looks.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/identity"
)

type appTool struct {
	tool *mcp.Tool
	run  func(args map[string]any) *mcp.CallToolResult
	// runIn: in place of run, for one that waits as long as its request does and checks for itself who may use it.
	runIn func(ctx context.Context, args map[string]any) *mcp.CallToolResult
}

// appTools are the shell's own tools: an app installed from a folder, the apps
// installed, and the connectors (connectors.go).
func (s *shell) appTools(edits *turnEdits) []appTool {
	tools := []appTool{
		appAPITool(),
		{
			tool: &mcp.Tool{Name: "list_apps", Title: "The installed apps", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
				Description: identity.Say("The web apps installed in {product}: each one's id, name, version and description."),
				InputSchema: map[string]any{"type": "object"}},
			run: func(map[string]any) *mcp.CallToolResult {
				var out strings.Builder
				for _, app := range s.Apps() {
					fmt.Fprintf(&out, "%s: %s %s. %s\n", app.ID, app.Name, app.Version, app.Description)
				}
				if out.Len() == 0 {
					return textResult("No apps are installed.")
				}
				return textResult(out.String())
			},
		},
	}
	if edits != nil && edits.turn.spec.Make != "" {
		// Creator has the API reference and the open project's read and save operations.
		return append(tools[:1], edits.tools(s)...)
	}
	tools = append(tools, s.installTool(edits))
	if edits != nil {
		tools = append(tools, edits.tools(s)...)
	}
	return append(tools, s.connectorTools(edits != nil)...)
}

func (s *shell) installTool(edits *turnEdits) appTool {
	description := identity.Say("Install a web app in {product} from a folder on this computer, or update the one installed with its id. ")
	install := s.installApp
	if edits != nil {
		description = "Install a new app from a complete local folder. For an existing app use read_app and deploy_app. "
		install = func(folder string) (AppInfo, error) { return edits.install(s, folder) }
	}
	return appTool{
		tool: &mcp.Tool{Name: "install_app", Title: "Install an app",
			Description: description +
				"The folder holds app.json and the app's page, index.html, with what the page loads beside it (relative paths): " +
				"any framework or library it uses too, so it works offline. " +
				`app.json: {"id": lowercase letters, digits and dashes, "name", "version", "description", "icon": an image file in the folder}. ` +
				identity.Say("{product} serves the folder as the app's own site, and its icon shows on the {product} home."),
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"folder": strProp("The app's folder: an absolute path"),
			}, "required": []string{"folder"}}},
		run: func(args map[string]any) *mcp.CallToolResult {
			folder, _ := args["folder"].(string)
			app, err := install(folder)
			if err != nil {
				return errorResult("%s", err)
			}
			return textResult(fmt.Sprintf("Installed %s %s (%s). It is on the %s home now.", app.Name, app.Version, app.ID, identity.This.Name))
		},
	}
}

// Only run a local tool after decoding its entire argument object.
func toolHandler(run func(context.Context, map[string]any) *mcp.CallToolResult) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := gates.DecodeArguments(req.Params.Arguments)
		if err != nil {
			return errorResult("%s", err), nil
		}
		return run(ctx, args), nil
	}
}

type toolServer interface {
	AddTool(*mcp.Tool, mcp.ToolHandler)
}

func (s *shell) addAppTools(srv toolServer, edits *turnEdits) {
	for _, t := range s.appTools(edits) {
		srv.AddTool(t.tool, toolHandler(func(_ context.Context, args map[string]any) *mcp.CallToolResult { return t.run(args) }))
	}
}

// installApp installs the app in folder and adds what its graph declares, as
// the shell does for its apps as it starts.
func (s *shell) installApp(folder string) (AppInfo, error) {
	if folder == "" || !filepath.IsAbs(folder) {
		return AppInfo{}, errors.New("the folder must be an absolute path")
	}
	return s.addApp(folder, folder, true)
}

// appAPITool is app_api, the same for every caller.
func appAPITool() appTool {
	return appTool{
		tool: &mcp.Tool{Name: "app_api", Title: "What an app can use", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
			Description: identity.Say("What a web app for {product} consists of, what its pages can and can't do, and the interfaces they have."),
			InputSchema: objectSchema(map[string]any{"part": map[string]any{"type": "string", "enum": []string{"app", "data", "work"}, "default": "app",
				"description": "app: the package and app.json, the rules the pages run under, and the module app.js with saved data, other sites and the names an app's pages meet by on several devices. " +
					"data: saved data, other sites and QR codes without that module. " +
					"work: operations as MCP tools, actions, tasks for an agent runtime, connections to services and calls that wait for the person"}})},
		run: func(args map[string]any) *mcp.CallToolResult {
			switch part := str(args, "part"); part {
			case "", "app":
				return textResult(appAPI)
			case "data":
				return textResult(dataAPI)
			case "work":
				return textResult(workAPI)
			default:
				return errorResult(`No part %q: "app", "data" and "work" are the three.`, part)
			}
		},
	}
}
