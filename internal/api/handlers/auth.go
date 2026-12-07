package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kilnix/kilnix/internal/auth"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
)

// AuthHandler 登录与当前用户信息。
type AuthHandler struct{}

// NewAuthHandler 构造。
func NewAuthHandler() *AuthHandler {
	return &AuthHandler{}
}

type userInfo struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Email    string `json:"email"`
}

func toUserInfo(u *model.User) userInfo {
	return userInfo{ID: u.ID, Username: u.Username, Role: u.Role, Email: u.Email}
}

// Login 用户名密码登录
// POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var body struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写用户名和密码"})
		return
	}
	u, err := repo.GetUserByUsername(body.Username)
	if err != nil || !auth.CheckPassword(u.PasswordHash, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}
	token, err := auth.IssueToken(u)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": toUserInfo(u)})
}

// Me 当前登录用户
// GET /api/v1/auth/me
func (h *AuthHandler) Me(c *gin.Context) {
	v, _ := c.Get("claims")
	claims, _ := v.(*auth.Claims)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	u, err := repo.GetUserByID(claims.UserID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": toUserInfo(u)})
}
