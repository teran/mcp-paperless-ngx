package main

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"

	"github.com/teran/mcp-paperless-ngx/config"
	"github.com/teran/mcp-paperless-ngx/handlers"
)

// logToolSurface emits one startup log line per registered tool (L10/N45):
// the set of tools returned by tools/list. It runs only when logging is
// enabled (L02, N45): when cfg.LogLevel is empty, it is a no-op, and the
// underlying logrus logger is also pointed at io.Discard by setupLogging, so
// no output is produced either way.
//
// All mcp-paperless-ngx tools are statically registered at startup with no
// outbound requests (A02), so every tool carries always_present=true (L11).
func logToolSurface(cfg *config.Config, tools []*mcp.Tool) {
	if cfg.LogLevel == "" {
		return
	}

	for _, t := range tools {
		logrus.WithFields(logrus.Fields{
			"tool":           handlers.SanitizeLog(t.Name),
			"title":          handlers.SanitizeLog(t.Title),
			"always_present": true,
		}).Info("registered tool")
	}
}
