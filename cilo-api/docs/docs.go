// Package docs serves the API documentation of cilo-api (DROID.md:
// "dokumentasi postman dan swagger"). The canonical OpenAPI 3 spec lives in
// openapi.json next to this file and is embedded into the binary; the
// Postman collection lives in postman_collection.json (repo file).
package docs

import _ "embed"

// OpenAPISpec is the raw OpenAPI 3.0.3 document (served at /swagger.json).
//
//go:embed openapi.json
var OpenAPISpec []byte

// SwaggerUIPage is a minimal HTML page that renders OpenAPISpec with the
// Swagger UI distribution loaded from a public CDN (served at /swagger).
const SwaggerUIPage = `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width, initial-scale=1"/>
  <title>Cilo API — Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"/>
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>
  window.onload = function () {
    window.ui = SwaggerUIBundle({
      url: "/swagger.json",
      dom_id: "#swagger-ui",
      deepLinking: true,
      persistAuthorization: true,
      tryItOutEnabled: true
    });
  };
</script>
</body>
</html>
`
