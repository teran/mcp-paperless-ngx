package main

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"

	"github.com/teran/mcp-paperless-ngx/config"
	"github.com/teran/mcp-paperless-ngx/handlers"
)

// logToolSurface emits one startup log line per registered tool (L10/N45):
// the set of tools returned by tools/list. Logging is enabled by default, so
// the surface is always emitted.
//
// All mcp-paperless-ngx tools are statically registered at startup with no
// outbound requests (A02), so every tool carries always_present=true (L11).
func logToolSurface(_ *config.Config, tools []*mcp.Tool) {
	for _, t := range tools {
		logrus.WithFields(logrus.Fields{
			"tool":           handlers.SanitizeLog(t.Name),
			"title":          handlers.SanitizeLog(t.Title),
			"always_present": true,
		}).Info("registered tool")
	}
}
