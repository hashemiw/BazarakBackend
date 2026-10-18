package webui

import (
	"embed"
	"github.com/gin-gonic/gin"
	"io/fs"
	"net/http"
)

//go:embed dist
var files embed.FS

func Register(r *gin.Engine) {
	root, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	server := http.FileServer(http.FS(root))
	for _, path := range []string{"/", "/app.js", "/style.css", "/roadmap.json", "/assets/*filepath"} {
		r.GET(path, func(c *gin.Context) {
			c.Header("X-Content-Type-Options", "nosniff")
			c.Header("Referrer-Policy", "same-origin")
			c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
			c.Header("Cache-Control", "no-cache")
			server.ServeHTTP(c.Writer, c.Request)
		})
	}
}
