package middleware

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func CORS() gin.HandlerFunc {
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowCredentials = true
	config.AllowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}
	config.AllowHeaders = []string{"*"}
	return cors.New(config)
}

func RelayCORS() gin.HandlerFunc {
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowCredentials = false
	config.AllowMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	config.AllowHeaders = []string{"*", "Authorization"}
	return cors.New(config)
}

func RelayPathCORS() gin.HandlerFunc {
	relayCORS := RelayCORS()
	return func(c *gin.Context) {
		if !IsRelayCORSPath(c.Request.URL.Path) {
			return
		}
		relayCORS(c)
	}
}

func IsRelayCORSPath(path string) bool {
	switch {
	case hasPathPrefix(path, "/v1"),
		hasPathPrefix(path, "/v1beta"),
		hasPathPrefix(path, "/mj"),
		hasPathPrefix(path, "/dashboard/billing"),
		hasPathPrefix(path, "/api/usage/token"),
		path == "/api/log/token":
		return true
	}
	trimmed := strings.TrimPrefix(path, "/")
	first, rest, ok := strings.Cut(trimmed, "/")
	if !ok || first == "" || first == "api" || first == "pg" || first == "assets" {
		return false
	}
	return rest == "mj" || strings.HasPrefix(rest, "mj/")
}

func hasPathPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func Version() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-New-Api-Version", common.Version)
		c.Next()
	}
}
