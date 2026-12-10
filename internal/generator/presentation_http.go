package generator

import "github.com/adamf0/vitru/internal/config"

func httpTemplatesFor(framework string) (httpTmpl, testTmpl string) {
	switch framework {
	case config.HTTPFiber:
		return tmplPresentationHTTPFiber, tmplPresentationHTTPTestFiber
	case config.HTTPGin:
		return tmplPresentationHTTPGin, tmplPresentationHTTPTestRouter
	case config.HTTPEcho:
		return tmplPresentationHTTPEcho, tmplPresentationHTTPTestRouter
	default:
		return tmplPresentationHTTP, tmplPresentationHTTPTestRouter
	}
}

const tmplPresentationHTTPFiber = `package {{.HttpPkg}}

{{- if .HasCRUD}}
import (
{{- if .NeedsTime}}
	"time"
{{- end}}

	"github.com/gofiber/fiber/v2"

{{- if or .CQRS .Attrs}}
	commondomain "{{.CommonImport}}/domain"
{{- end}}
{{- if .CQRS}}
	commonmediator "{{.CommonImport}}/mediator"
{{- end}}
	commonpres "{{.CommonImport}}/presentation"
{{- if or .CQRS .SameDomainPort}}
	dom "{{.DomainImport}}"
{{- end}}
{{- if .CQRS}}
	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
{{- else}}
	app "{{.AppImport}}"
{{- if and (not .SameDomainPort) (not .SamePortApp)}}
	port "{{.PortImport}}"
{{- end}}
{{- end}}
)

{{- if .Attrs}}

type {{.Domain}}Payload struct {
{{- range .Attrs}}
	{{.Pascal}} {{.Type}} ` + "`json:\"{{.Snake}}\" form:\"{{.Snake}}\"`" + `
{{- end}}
}
{{- end}}

{{- if .CQRS}}
func Module{{.Domain}}(router *fiber.App) {
	router.Post("/{{.Route}}", Create{{.Domain}}HandlerFunc)
	router.Put("/{{.Route}}/:uuid", Update{{.Domain}}HandlerFunc)
	router.Delete("/{{.Route}}/:uuid", Delete{{.Domain}}HandlerFunc)
	router.Get("/{{.Route}}/:uuid", Get{{.Domain}}HandlerFunc)
	router.Get("/{{.RoutePlural}}", GetAll{{.DomainPlural}}HandlerFunc)
}

// Create{{.Domain}}HandlerFunc godoc
// @Summary Create new {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Router /{{.Route}} [post]
func Create{{.Domain}}HandlerFunc(c *fiber.Ctx) error {
{{- if .Attrs}}
	var p {{.Domain}}Payload
	if err := c.BodyParser(&p); err != nil {
		return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
	}
{{- end}}
	cmd := create.Create{{.Domain}}Command{
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[create.Create{{.Domain}}Command, string](c.UserContext(), cmd)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.JsonUUID(c, uid)
}

// Update{{.Domain}}HandlerFunc godoc
// @Summary Update existing {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [put]
func Update{{.Domain}}HandlerFunc(c *fiber.Ctx) error {
{{- if .Attrs}}
	var p {{.Domain}}Payload
	if err := c.BodyParser(&p); err != nil {
		return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
	}
{{- end}}
	cmd := update.Update{{.Domain}}Command{
		Uuid: c.Params("uuid"),
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[update.Update{{.Domain}}Command, string](c.UserContext(), cmd)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.JsonUUID(c, uid)
}

// Delete{{.Domain}}HandlerFunc godoc
// @Summary Delete {{.Domain}}
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [delete]
func Delete{{.Domain}}HandlerFunc(c *fiber.Ctx) error {
	cmd := del.Delete{{.Domain}}Command{Uuid: c.Params("uuid")}
	uid, err := commonmediator.Send[del.Delete{{.Domain}}Command, string](c.UserContext(), cmd)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.JsonUUID(c, uid)
}

// Get{{.Domain}}HandlerFunc godoc
// @Summary Get {{.Domain}} by UUID
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} dom.{{.Domain}}
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [get]
func Get{{.Domain}}HandlerFunc(c *fiber.Ctx) error {
	q := get.Get{{.Domain}}ByUuidQuery{Uuid: c.Params("uuid")}
	item, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](c.UserContext(), q)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.WriteJSON(c, fiber.StatusOK, item)
}

// GetAll{{.DomainPlural}}HandlerFunc godoc
// @Summary List {{.DomainPlural}}
// @Tags {{.Domain}}
// @Produce json
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Param search query string false "Search keyword"
// @Param filters query string false "Filters (field:op:value;...)"
// @Success 200 {object} commondomain.Paged[dom.{{.Domain}}]
// @Router /{{.RoutePlural}} [get]
func GetAll{{.DomainPlural}}HandlerFunc(c *fiber.Ctx) error {
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	limit := c.QueryInt("limit", 10)
	if limit < 1 {
		limit = 10
	}
	query := getAll.GetAll{{.DomainPlural}}Query{
		Search:        c.Query("search"),
		SearchFilters: commonpres.ParseSearchFilters(c.Query("filters")),
		Page:          &page,
		Limit:         &limit,
	}
	res, err := commonmediator.Send[getAll.GetAll{{.DomainPlural}}Query, commondomain.Paged[dom.{{.Domain}}]](c.UserContext(), query)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.WriteJSON(c, fiber.StatusOK, res)
}
{{- else}}
{{- if .SamePortApp}}
func Module{{.Domain}}(router *fiber.App, repo app.I{{.RepoBase}}Repository) {
{{- else if .SameDomainPort}}
func Module{{.Domain}}(router *fiber.App, repo dom.I{{.RepoBase}}Repository) {
{{- else}}
func Module{{.Domain}}(router *fiber.App, repo port.I{{.RepoBase}}Repository) {
{{- end}}
	svc := app.New{{.Domain}}Service(repo)

	router.Post("/{{.Route}}", func(c *fiber.Ctx) error {
{{- if .Attrs}}
		var p {{.Domain}}Payload
		if err := c.BodyParser(&p); err != nil {
			return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		}
{{- end}}
		uid, err := svc.Create(c.UserContext(){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.JsonUUID(c, uid)
	})

	router.Put("/{{.Route}}/:uuid", func(c *fiber.Ctx) error {
{{- if .Attrs}}
		var p {{.Domain}}Payload
		if err := c.BodyParser(&p); err != nil {
			return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		}
{{- end}}
		uid, err := svc.Update(c.UserContext(), c.Params("uuid"){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.JsonUUID(c, uid)
	})

	router.Delete("/{{.Route}}/:uuid", func(c *fiber.Ctx) error {
		uid, err := svc.Delete(c.UserContext(), c.Params("uuid"))
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.JsonUUID(c, uid)
	})

	router.Get("/{{.Route}}/:uuid", func(c *fiber.Ctx) error {
		item, err := svc.GetByUuid(c.UserContext(), c.Params("uuid"))
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.WriteJSON(c, fiber.StatusOK, item)
	})

	router.Get("/{{.RoutePlural}}", func(c *fiber.Ctx) error {
		page := c.QueryInt("page", 1)
		if page < 1 {
			page = 1
		}
		limit := c.QueryInt("limit", 10)
		if limit < 1 {
			limit = 10
		}
		res, err := svc.GetAll(c.UserContext(), c.Query("search"), commonpres.ParseSearchFilters(c.Query("filters")), &page, &limit)
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.WriteJSON(c, fiber.StatusOK, res)
	})
}
{{- end}}
{{- else}}
import (
	"github.com/gofiber/fiber/v2"

	commonpres "{{.CommonImport}}/presentation"
)

func Module{{.Domain}}(router *fiber.App) {
	router.Get("/{{.Route}}/health", func(c *fiber.Ctx) error {
		return commonpres.WriteJSON(c, fiber.StatusOK, map[string]string{"module": "{{.Module}}", "status": "ok"})
	})
}
{{- end}}
`

const tmplPresentationHTTPGin = `package {{.HttpPkg}}

{{- if .HasCRUD}}
import (
	"net/http"
	"strconv"
{{- if .NeedsTime}}
	"time"
{{- end}}

	"github.com/gin-gonic/gin"

{{- if or .CQRS .Attrs}}
	commondomain "{{.CommonImport}}/domain"
{{- end}}
{{- if .CQRS}}
	commonmediator "{{.CommonImport}}/mediator"
{{- end}}
	commonpres "{{.CommonImport}}/presentation"
{{- if or .CQRS .SameDomainPort}}
	dom "{{.DomainImport}}"
{{- end}}
{{- if .CQRS}}
	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
{{- else}}
	app "{{.AppImport}}"
{{- if and (not .SameDomainPort) (not .SamePortApp)}}
	port "{{.PortImport}}"
{{- end}}
{{- end}}
)

{{- if .Attrs}}

type {{.Domain}}Payload struct {
{{- range .Attrs}}
	{{.Pascal}} {{.Type}} ` + "`json:\"{{.Snake}}\" form:\"{{.Snake}}\"`" + `
{{- end}}
}
{{- end}}

{{- if .CQRS}}
func Module{{.Domain}}(router *gin.Engine) {
	router.POST("/{{.Route}}", Create{{.Domain}}HandlerFunc)
	router.PUT("/{{.Route}}/:uuid", Update{{.Domain}}HandlerFunc)
	router.DELETE("/{{.Route}}/:uuid", Delete{{.Domain}}HandlerFunc)
	router.GET("/{{.Route}}/:uuid", Get{{.Domain}}HandlerFunc)
	router.GET("/{{.RoutePlural}}", GetAll{{.DomainPlural}}HandlerFunc)
}

// Create{{.Domain}}HandlerFunc godoc
// @Summary Create new {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Router /{{.Route}} [post]
func Create{{.Domain}}HandlerFunc(c *gin.Context) {
{{- if .Attrs}}
	var p {{.Domain}}Payload
	if err := c.ShouldBind(&p); err != nil {
		commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		return
	}
{{- end}}
	cmd := create.Create{{.Domain}}Command{
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[create.Create{{.Domain}}Command, string](c.Request.Context(), cmd)
	if err != nil {
		commonpres.HandleError(c, err)
		return
	}
	commonpres.JsonUUID(c, uid)
}

// Update{{.Domain}}HandlerFunc godoc
// @Summary Update existing {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [put]
func Update{{.Domain}}HandlerFunc(c *gin.Context) {
{{- if .Attrs}}
	var p {{.Domain}}Payload
	if err := c.ShouldBind(&p); err != nil {
		commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		return
	}
{{- end}}
	cmd := update.Update{{.Domain}}Command{
		Uuid: c.Param("uuid"),
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[update.Update{{.Domain}}Command, string](c.Request.Context(), cmd)
	if err != nil {
		commonpres.HandleError(c, err)
		return
	}
	commonpres.JsonUUID(c, uid)
}

// Delete{{.Domain}}HandlerFunc godoc
// @Summary Delete {{.Domain}}
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [delete]
func Delete{{.Domain}}HandlerFunc(c *gin.Context) {
	cmd := del.Delete{{.Domain}}Command{Uuid: c.Param("uuid")}
	uid, err := commonmediator.Send[del.Delete{{.Domain}}Command, string](c.Request.Context(), cmd)
	if err != nil {
		commonpres.HandleError(c, err)
		return
	}
	commonpres.JsonUUID(c, uid)
}

// Get{{.Domain}}HandlerFunc godoc
// @Summary Get {{.Domain}} by UUID
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} dom.{{.Domain}}
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [get]
func Get{{.Domain}}HandlerFunc(c *gin.Context) {
	q := get.Get{{.Domain}}ByUuidQuery{Uuid: c.Param("uuid")}
	item, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](c.Request.Context(), q)
	if err != nil {
		commonpres.HandleError(c, err)
		return
	}
	commonpres.WriteJSON(c, http.StatusOK, item)
}

// GetAll{{.DomainPlural}}HandlerFunc godoc
// @Summary List {{.DomainPlural}}
// @Tags {{.Domain}}
// @Produce json
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Param search query string false "Search keyword"
// @Param filters query string false "Filters (field:op:value;...)"
// @Success 200 {object} commondomain.Paged[dom.{{.Domain}}]
// @Router /{{.RoutePlural}} [get]
func GetAll{{.DomainPlural}}HandlerFunc(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit < 1 {
		limit = 10
	}
	query := getAll.GetAll{{.DomainPlural}}Query{
		Search:        c.Query("search"),
		SearchFilters: commonpres.ParseSearchFilters(c.Query("filters")),
		Page:          &page,
		Limit:         &limit,
	}
	res, err := commonmediator.Send[getAll.GetAll{{.DomainPlural}}Query, commondomain.Paged[dom.{{.Domain}}]](c.Request.Context(), query)
	if err != nil {
		commonpres.HandleError(c, err)
		return
	}
	commonpres.WriteJSON(c, http.StatusOK, res)
}
{{- else}}
{{- if .SamePortApp}}
func Module{{.Domain}}(router *gin.Engine, repo app.I{{.RepoBase}}Repository) {
{{- else if .SameDomainPort}}
func Module{{.Domain}}(router *gin.Engine, repo dom.I{{.RepoBase}}Repository) {
{{- else}}
func Module{{.Domain}}(router *gin.Engine, repo port.I{{.RepoBase}}Repository) {
{{- end}}
	svc := app.New{{.Domain}}Service(repo)

	router.POST("/{{.Route}}", func(c *gin.Context) {
{{- if .Attrs}}
		var p {{.Domain}}Payload
		if err := c.ShouldBind(&p); err != nil {
			commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
			return
		}
{{- end}}
		uid, err := svc.Create(c.Request.Context(){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			commonpres.HandleError(c, err)
			return
		}
		commonpres.JsonUUID(c, uid)
	})

	router.PUT("/{{.Route}}/:uuid", func(c *gin.Context) {
{{- if .Attrs}}
		var p {{.Domain}}Payload
		if err := c.ShouldBind(&p); err != nil {
			commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
			return
		}
{{- end}}
		uid, err := svc.Update(c.Request.Context(), c.Param("uuid"){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			commonpres.HandleError(c, err)
			return
		}
		commonpres.JsonUUID(c, uid)
	})

	router.DELETE("/{{.Route}}/:uuid", func(c *gin.Context) {
		uid, err := svc.Delete(c.Request.Context(), c.Param("uuid"))
		if err != nil {
			commonpres.HandleError(c, err)
			return
		}
		commonpres.JsonUUID(c, uid)
	})

	router.GET("/{{.Route}}/:uuid", func(c *gin.Context) {
		item, err := svc.GetByUuid(c.Request.Context(), c.Param("uuid"))
		if err != nil {
			commonpres.HandleError(c, err)
			return
		}
		commonpres.WriteJSON(c, http.StatusOK, item)
	})

	router.GET("/{{.RoutePlural}}", func(c *gin.Context) {
		page, _ := strconv.Atoi(c.Query("page"))
		if page < 1 {
			page = 1
		}
		limit, _ := strconv.Atoi(c.Query("limit"))
		if limit < 1 {
			limit = 10
		}
		res, err := svc.GetAll(c.Request.Context(), c.Query("search"), commonpres.ParseSearchFilters(c.Query("filters")), &page, &limit)
		if err != nil {
			commonpres.HandleError(c, err)
			return
		}
		commonpres.WriteJSON(c, http.StatusOK, res)
	})
}
{{- end}}
{{- else}}
import (
	"net/http"

	"github.com/gin-gonic/gin"

	commonpres "{{.CommonImport}}/presentation"
)

func Module{{.Domain}}(router *gin.Engine) {
	router.GET("/{{.Route}}/health", func(c *gin.Context) {
		commonpres.WriteJSON(c, http.StatusOK, map[string]string{"module": "{{.Module}}", "status": "ok"})
	})
}
{{- end}}
`

const tmplPresentationHTTPEcho = `package {{.HttpPkg}}

{{- if .HasCRUD}}
import (
	"net/http"
	"strconv"
{{- if .NeedsTime}}
	"time"
{{- end}}

	"github.com/labstack/echo/v4"

{{- if or .CQRS .Attrs}}
	commondomain "{{.CommonImport}}/domain"
{{- end}}
{{- if .CQRS}}
	commonmediator "{{.CommonImport}}/mediator"
{{- end}}
	commonpres "{{.CommonImport}}/presentation"
{{- if or .CQRS .SameDomainPort}}
	dom "{{.DomainImport}}"
{{- end}}
{{- if .CQRS}}
	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
{{- else}}
	app "{{.AppImport}}"
{{- if and (not .SameDomainPort) (not .SamePortApp)}}
	port "{{.PortImport}}"
{{- end}}
{{- end}}
)

{{- if .Attrs}}

type {{.Domain}}Payload struct {
{{- range .Attrs}}
	{{.Pascal}} {{.Type}} ` + "`json:\"{{.Snake}}\" form:\"{{.Snake}}\"`" + `
{{- end}}
}
{{- end}}

{{- if .CQRS}}
func Module{{.Domain}}(router *echo.Echo) {
	router.POST("/{{.Route}}", Create{{.Domain}}HandlerFunc)
	router.PUT("/{{.Route}}/:uuid", Update{{.Domain}}HandlerFunc)
	router.DELETE("/{{.Route}}/:uuid", Delete{{.Domain}}HandlerFunc)
	router.GET("/{{.Route}}/:uuid", Get{{.Domain}}HandlerFunc)
	router.GET("/{{.RoutePlural}}", GetAll{{.DomainPlural}}HandlerFunc)
}

// Create{{.Domain}}HandlerFunc godoc
// @Summary Create new {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Router /{{.Route}} [post]
func Create{{.Domain}}HandlerFunc(c echo.Context) error {
{{- if .Attrs}}
	var p {{.Domain}}Payload
	if err := c.Bind(&p); err != nil {
		return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
	}
{{- end}}
	cmd := create.Create{{.Domain}}Command{
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[create.Create{{.Domain}}Command, string](c.Request().Context(), cmd)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.JsonUUID(c, uid)
}

// Update{{.Domain}}HandlerFunc godoc
// @Summary Update existing {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [put]
func Update{{.Domain}}HandlerFunc(c echo.Context) error {
{{- if .Attrs}}
	var p {{.Domain}}Payload
	if err := c.Bind(&p); err != nil {
		return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
	}
{{- end}}
	cmd := update.Update{{.Domain}}Command{
		Uuid: c.Param("uuid"),
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[update.Update{{.Domain}}Command, string](c.Request().Context(), cmd)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.JsonUUID(c, uid)
}

// Delete{{.Domain}}HandlerFunc godoc
// @Summary Delete {{.Domain}}
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [delete]
func Delete{{.Domain}}HandlerFunc(c echo.Context) error {
	cmd := del.Delete{{.Domain}}Command{Uuid: c.Param("uuid")}
	uid, err := commonmediator.Send[del.Delete{{.Domain}}Command, string](c.Request().Context(), cmd)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.JsonUUID(c, uid)
}

// Get{{.Domain}}HandlerFunc godoc
// @Summary Get {{.Domain}} by UUID
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} dom.{{.Domain}}
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [get]
func Get{{.Domain}}HandlerFunc(c echo.Context) error {
	q := get.Get{{.Domain}}ByUuidQuery{Uuid: c.Param("uuid")}
	item, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](c.Request().Context(), q)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.WriteJSON(c, http.StatusOK, item)
}

// GetAll{{.DomainPlural}}HandlerFunc godoc
// @Summary List {{.DomainPlural}}
// @Tags {{.Domain}}
// @Produce json
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Param search query string false "Search keyword"
// @Param filters query string false "Filters (field:op:value;...)"
// @Success 200 {object} commondomain.Paged[dom.{{.Domain}}]
// @Router /{{.RoutePlural}} [get]
func GetAll{{.DomainPlural}}HandlerFunc(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	if limit < 1 {
		limit = 10
	}
	query := getAll.GetAll{{.DomainPlural}}Query{
		Search:        c.QueryParam("search"),
		SearchFilters: commonpres.ParseSearchFilters(c.QueryParam("filters")),
		Page:          &page,
		Limit:         &limit,
	}
	res, err := commonmediator.Send[getAll.GetAll{{.DomainPlural}}Query, commondomain.Paged[dom.{{.Domain}}]](c.Request().Context(), query)
	if err != nil {
		return commonpres.HandleError(c, err)
	}
	return commonpres.WriteJSON(c, http.StatusOK, res)
}
{{- else}}
{{- if .SamePortApp}}
func Module{{.Domain}}(router *echo.Echo, repo app.I{{.RepoBase}}Repository) {
{{- else if .SameDomainPort}}
func Module{{.Domain}}(router *echo.Echo, repo dom.I{{.RepoBase}}Repository) {
{{- else}}
func Module{{.Domain}}(router *echo.Echo, repo port.I{{.RepoBase}}Repository) {
{{- end}}
	svc := app.New{{.Domain}}Service(repo)

	router.POST("/{{.Route}}", func(c echo.Context) error {
{{- if .Attrs}}
		var p {{.Domain}}Payload
		if err := c.Bind(&p); err != nil {
			return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		}
{{- end}}
		uid, err := svc.Create(c.Request().Context(){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.JsonUUID(c, uid)
	})

	router.PUT("/{{.Route}}/:uuid", func(c echo.Context) error {
{{- if .Attrs}}
		var p {{.Domain}}Payload
		if err := c.Bind(&p); err != nil {
			return commonpres.HandleError(c, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		}
{{- end}}
		uid, err := svc.Update(c.Request().Context(), c.Param("uuid"){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.JsonUUID(c, uid)
	})

	router.DELETE("/{{.Route}}/:uuid", func(c echo.Context) error {
		uid, err := svc.Delete(c.Request().Context(), c.Param("uuid"))
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.JsonUUID(c, uid)
	})

	router.GET("/{{.Route}}/:uuid", func(c echo.Context) error {
		item, err := svc.GetByUuid(c.Request().Context(), c.Param("uuid"))
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.WriteJSON(c, http.StatusOK, item)
	})

	router.GET("/{{.RoutePlural}}", func(c echo.Context) error {
		page, _ := strconv.Atoi(c.QueryParam("page"))
		if page < 1 {
			page = 1
		}
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		if limit < 1 {
			limit = 10
		}
		res, err := svc.GetAll(c.Request().Context(), c.QueryParam("search"), commonpres.ParseSearchFilters(c.QueryParam("filters")), &page, &limit)
		if err != nil {
			return commonpres.HandleError(c, err)
		}
		return commonpres.WriteJSON(c, http.StatusOK, res)
	})
}
{{- end}}
{{- else}}
import (
	"net/http"

	"github.com/labstack/echo/v4"

	commonpres "{{.CommonImport}}/presentation"
)

func Module{{.Domain}}(router *echo.Echo) {
	router.GET("/{{.Route}}/health", func(c echo.Context) error {
		return commonpres.WriteJSON(c, http.StatusOK, map[string]string{"module": "{{.Module}}", "status": "ok"})
	})
}
{{- end}}
`

const tmplPresentationHTTPTestFiber = `package {{.HttpPkg}}

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
{{- if .NeedsTime}}
	"time"
{{- end}}

	"github.com/gofiber/fiber/v2"

{{- if .CQRS}}
	commonmediator "{{.CommonImport}}/mediator"
{{- end}}
	infra "{{.InfraImport}}"
)

func Test{{.Domain}}HTTPRoutes(t *testing.T) {
	router := fiber.New()
{{- if .CQRS}}
	commonmediator.Reset()
	if err := infra.RegisterModule{{.Domain}}(); err != nil {
		t.Fatal(err)
	}
	Module{{.Domain}}(router)
{{- else}}
	repo := infra.New{{.RepoBase}}Repository()
	Module{{.Domain}}(router, repo)
{{- end}}

	doReq := func(method, target string, body []byte) (int, []byte) {
		t.Helper()
		var r io.Reader
		if body != nil {
			r = bytes.NewReader(body)
		}
		req := httptest.NewRequest(method, target, r)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := router.Test(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, target, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

{{- if .Attrs}}
	createBody, _ := json.Marshal({{.Domain}}Payload{
{{- range .Attrs}}
		{{.Pascal}}: {{.SampleExpr}},
{{- end}}
	})
{{- else}}
	createBody := []byte("{}")
{{- end}}
	code, raw := doReq(http.MethodPost, "/{{.Route}}", createBody)
	if code != http.StatusOK {
		t.Fatalf("POST /{{.Route}} status=%d body=%s", code, string(raw))
	}

	var idResp map[string]string
	if err := json.Unmarshal(raw, &idResp); err != nil || idResp["uuid"] == "" {
		t.Fatalf("expected uuid in response, got %s", string(raw))
	}
	uid := idResp["uuid"]

	if code, raw = doReq(http.MethodGet, "/{{.Route}}/"+uid, nil); code != http.StatusOK {
		t.Fatalf("GET /{{.Route}}/{uuid} status=%d body=%s", code, string(raw))
	}

{{- if .Attrs}}
	updateBody, _ := json.Marshal({{.Domain}}Payload{
{{- range .Attrs}}
		{{.Pascal}}: {{.UpdateExpr}},
{{- end}}
	})
{{- else}}
	updateBody := []byte("{}")
{{- end}}
	if code, raw = doReq(http.MethodPut, "/{{.Route}}/"+uid, updateBody); code != http.StatusOK {
		t.Fatalf("PUT /{{.Route}}/{uuid} status=%d body=%s", code, string(raw))
	}

	if code, raw = doReq(http.MethodGet, "/{{.RoutePlural}}?page=1&limit=10", nil); code != http.StatusOK {
		t.Fatalf("GET /{{.RoutePlural}} status=%d body=%s", code, string(raw))
	}

	if code, raw = doReq(http.MethodDelete, "/{{.Route}}/"+uid, nil); code != http.StatusOK {
		t.Fatalf("DELETE /{{.Route}}/{uuid} status=%d body=%s", code, string(raw))
	}

	if code, _ = doReq(http.MethodGet, "/{{.Route}}/"+uid, nil); code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", code)
	}
}
`

const tmplPresentationHTTPTestRouter = `package {{.HttpPkg}}

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
{{- if .NeedsTime}}
	"time"
{{- end}}

{{- if eq .Framework "gin"}}
	"github.com/gin-gonic/gin"
{{- else if eq .Framework "echo"}}
	"github.com/labstack/echo/v4"
{{- end}}

{{- if .CQRS}}
	commonmediator "{{.CommonImport}}/mediator"
{{- end}}
	infra "{{.InfraImport}}"
)

func Test{{.Domain}}HTTPRoutes(t *testing.T) {
{{- if eq .Framework "gin"}}
	gin.SetMode(gin.TestMode)
	router := gin.New()
{{- else if eq .Framework "echo"}}
	router := echo.New()
{{- else}}
	router := http.NewServeMux()
{{- end}}
{{- if .CQRS}}
	commonmediator.Reset()
	if err := infra.RegisterModule{{.Domain}}(); err != nil {
		t.Fatal(err)
	}
	Module{{.Domain}}(router)
{{- else}}
	repo := infra.New{{.RepoBase}}Repository()
	Module{{.Domain}}(router, repo)
{{- end}}

{{- if .Attrs}}
	createBody, _ := json.Marshal({{.Domain}}Payload{
{{- range .Attrs}}
		{{.Pascal}}: {{.SampleExpr}},
{{- end}}
	})
{{- else}}
	createBody := []byte("{}")
{{- end}}
	req := httptest.NewRequest(http.MethodPost, "/{{.Route}}", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /{{.Route}} status=%d body=%s", rec.Code, rec.Body.String())
	}

	var idResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &idResp); err != nil || idResp["uuid"] == "" {
		t.Fatalf("expected uuid in response, got %s", rec.Body.String())
	}
	uid := idResp["uuid"]

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/{{.Route}}/"+uid, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /{{.Route}}/{uuid} status=%d body=%s", rec.Code, rec.Body.String())
	}

{{- if .Attrs}}
	updateBody, _ := json.Marshal({{.Domain}}Payload{
{{- range .Attrs}}
		{{.Pascal}}: {{.UpdateExpr}},
{{- end}}
	})
{{- else}}
	updateBody := []byte("{}")
{{- end}}
	req = httptest.NewRequest(http.MethodPut, "/{{.Route}}/"+uid, bytes.NewReader(updateBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /{{.Route}}/{uuid} status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/{{.RoutePlural}}?page=1&limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /{{.RoutePlural}} status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/{{.Route}}/"+uid, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /{{.Route}}/{uuid} status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/{{.Route}}/"+uid, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", rec.Code)
	}
}
`
