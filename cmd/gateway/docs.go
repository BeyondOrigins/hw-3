package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"

	"hw-3/api"
)

const swaggerUICDN = "https://unpkg.com/swagger-ui-dist@5.36.0/"

const swaggerPage = `<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>ВышBuild API</title>
  <link rel="stylesheet" href="/docs/assets/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="/docs/assets/swagger-ui-bundle.js"></script>
  <script>
    SwaggerUIBundle({
      dom_id: "#swagger-ui",
      url: "/openapi.yml",
      validatorUrl: null,
    });
  </script>
</body>
</html>
`

func registerDocumentation(mux *http.ServeMux) {
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, swaggerPage)
	})
	mux.HandleFunc("GET /openapi.yml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		io.WriteString(w, api.OpenAPI)
	})

	assetDirectory := os.Getenv("SWAGGER_UI_DIR")
	mux.HandleFunc("GET /docs/assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if name != "swagger-ui.css" && name != "swagger-ui-bundle.js" {
			http.NotFound(w, r)
			return
		}
		if assetDirectory == "" {
			http.Redirect(w, r, swaggerUICDN+name, http.StatusTemporaryRedirect)
			return
		}
		http.ServeFile(w, r, filepath.Join(assetDirectory, name))
	})
}
