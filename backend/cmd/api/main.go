package main

import (
	"errors"
	"log"
	"net/http"
	"os" 
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv" 
	
	"billevents/backend/internal/config" 
)

func main() {
	// on a laptop, read settings from .env if the file exists.
	// A missing file is fine (a real server has none). A broken file is an error.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("read .env: ", err)
	}

	// build our settings. Stop right here if one is wrong.
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}

	// no debug noise in production.
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.Default()

	// We are not behind a proxy yet, so trust none.
	if err := router.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}

	// Return 405 for a wrong method instead of 404.
	router.HandleMethodNotAllowed = true

	// Every error from our API is JSON, never plain text.
	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	})
	router.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "method not allowed"})
	})

	router.GET("/health", handleHealth)

	srv := &http.Server{
		Addr:              cfg.Addr, 
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("BillEvents API listening on http://%s (env: %s)", srv.Addr, cfg.Env) // NEW

	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}