package static

import (
	"embed"
	"html/template"
	"net/http"

	"github.com/gin-gonic/gin"
)

//go:embed *.html *.css *.js favicon.ico logo.svg
var assets embed.FS

func Template() *template.Template {
	return template.Must(template.ParseFS(assets, "*.html"))
}

func HandleResources(public, dashboard gin.IRouter) {
	public.GET("/favicon.ico", resource("favicon.ico", "image/x-icon"))
	public.GET("/logo.svg", resource("logo.svg", "image/svg+xml"))
	public.GET("/lib/theme.js", resource("theme.js", "application/javascript"))
	public.GET("/lib/login.js", resource("login.js", "application/javascript"))
	public.GET("/lib/login.css", resource("login.css", "text/css"))
	for _, name := range []string{"dashboard", "logs"} {
		dashboard.GET("/lib/"+name+".js", resource(name+".js", "application/javascript"))
		dashboard.GET("/lib/"+name+".css", resource(name+".css", "text/css"))
	}
}

func resource(name, contentType string) gin.HandlerFunc {
	data, err := assets.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return func(c *gin.Context) {
		c.Data(http.StatusOK, contentType, data)
	}
}
