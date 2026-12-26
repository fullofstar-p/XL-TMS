package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"xl-tms/internal/config"
	"xl-tms/internal/db"
	"xl-tms/internal/handler"
	"xl-tms/internal/marketing"
	"xl-tms/internal/replay"
)

func main() {
	cfg := config.Load()

	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db failed: %v", err)
	}
	defer sqlDB.Close()

	if err := db.EnsureHourlyStats(sqlDB); err != nil {
		log.Printf("[startup] warn: ensure hourly stats failed: %v", err)
	}
	if err := marketing.EnsureProfiles(sqlDB); err != nil {
		log.Printf("[startup] warn: ensure marketing profiles failed: %v", err)
	}

	hub := replay.NewHub(sqlDB)
	srv := handler.NewServer(sqlDB, hub)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), corsMiddleware())

	srv.Register(r)

	// Serve built Vue SPA if present
	if st, err := os.Stat(cfg.StaticDir); err == nil && st.IsDir() {
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") || strings.HasPrefix(c.Request.URL.Path, "/ws/") {
				c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
				return
			}
			reqPath := filepath.Join(cfg.StaticDir, filepath.Clean(c.Request.URL.Path))
			if info, err := os.Stat(reqPath); err == nil && !info.IsDir() {
				c.File(reqPath)
				return
			}
			c.File(filepath.Join(cfg.StaticDir, "index.html"))
		})
	}

	log.Printf("祥龙物流 TMS 后端启动成功: http://localhost%s (DB: %s)", cfg.Addr, cfg.DBPath)
	if err := r.Run(cfg.Addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
