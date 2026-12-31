package api

import (
	"embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

// F4（ROADMAP P1）：OpenAPI 文档与 Swagger UI。
// openapi.yaml 为手写规范（不引入 swaggo 注解依赖），随二进制 embed 分发。

//go:embed openapi.yaml
var openapiFS embed.FS

// handleOpenapiYAML 输出 OpenAPI 3.0 规范文件
func handleOpenapiYAML(c *gin.Context) {
	data, err := openapiFS.ReadFile("openapi.yaml")
	if err != nil {
		c.String(http.StatusInternalServerError, "openapi.yaml 缺失: %v", err)
		return
	}
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", data)
}

// handleSwaggerUI 提供 Swagger UI 页面（静态 HTML，前端资源走 CDN，
// 无外部资源加载失败时不影响 API 本身——文档仅作浏览用途）
func handleSwaggerUI(c *gin.Context) {
	html := `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>JT-Simulate API 文档</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
<style>body{margin:0}</style>
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>
window.addEventListener('load', function () {
  SwaggerUIBundle({
    url: '/api/v1/openapi.yaml',
    dom_id: '#swagger-ui',
    docExpansion: 'none',
    persistAuthorization: true
  });
});
</script>
</body>
</html>`
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}
