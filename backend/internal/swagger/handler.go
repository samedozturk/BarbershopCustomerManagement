package swagger

import (
	"embed"
	"net/http"
)

//go:embed index.html openapi.yaml
var files embed.FS

func NewHandler() http.Handler {
	return http.FileServer(http.FS(files))
}
