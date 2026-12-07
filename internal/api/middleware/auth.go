// Package middleware HTTP 中间件：登录校验与角色权限。
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kilnix/kilnix/internal/auth"
	"github.com/kilnix/kilnix/internal/model"
)

// AuthRequired 校验 Bearer Token，并把 Claims 放入上下文。
// 浏览器发起 WebSocket 握手时无法自定义 Authorization 头，
// 因此同时兼容查询参数 token（如 wss://host/.../ws?token=xxx）。
func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if token == "" {
			token = strings.TrimSpace(c.Query("token"))
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		claims, err := auth.ParseToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
			return
		}
		c.Set("claims", claims)
		c.Next()
	}
}

// SuperAdminOnly 仅允许超管访问。
func SuperAdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		v, ok := c.Get("claims")
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		claims, ok := v.(*auth.Claims)
		if !ok || claims.Role != model.RoleSuperAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "仅超级管理员可访问"})
			return
		}
		c.Next()
	}
}
