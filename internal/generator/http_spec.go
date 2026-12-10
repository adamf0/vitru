package generator

import "github.com/adamf0/vitru/internal/config"

type httpSpec struct {
	Framework    string
	GoModRequire string
	RouterImport string
	RouterType   string
	RouterInit   string
}

func resolveHTTPSpec(framework string) httpSpec {
	switch framework {
	case config.HTTPFiber:
		return httpSpec{
			Framework:    config.HTTPFiber,
			GoModRequire: "github.com/gofiber/fiber/v2 v2.52.16",
			RouterImport: "github.com/gofiber/fiber/v2",
			RouterType:   "*fiber.App",
			RouterInit:   "fiber.New()",
		}
	case config.HTTPGin:
		return httpSpec{
			Framework:    config.HTTPGin,
			GoModRequire: "github.com/gin-gonic/gin v1.12.0",
			RouterImport: "github.com/gin-gonic/gin",
			RouterType:   "*gin.Engine",
			RouterInit:   "gin.Default()",
		}
	case config.HTTPEcho:
		return httpSpec{
			Framework:    config.HTTPEcho,
			GoModRequire: "github.com/labstack/echo/v4 v4.16.6",
			RouterImport: "github.com/labstack/echo/v4",
			RouterType:   "*echo.Echo",
			RouterInit:   "echo.New()",
		}
	default:
		return httpSpec{
			Framework:    config.HTTPStdlib,
			RouterImport: "net/http",
			RouterType:   "*http.ServeMux",
			RouterInit:   "http.NewServeMux()",
		}
	}
}
