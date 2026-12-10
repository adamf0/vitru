package generator

import (
	"path/filepath"

	"github.com/adamf0/vitru/internal/arch"
)

func generateCommon(w *Writer, spec arch.Spec, goModule, httpFW string) error {
	commonRel := spec.CommonRel()
	commonImport := goModule + "/" + filepath.ToSlash(commonRel)
	hs := resolveHTTPSpec(httpFW)

	files := map[string]string{
		filepath.Join(commonRel, "domain", "IDomainEvent.go"):     tmplCommonIDomainEvent,
		filepath.Join(commonRel, "domain", "Entity.go"):           tmplCommonEntity,
		filepath.Join(commonRel, "domain", "Error.go"):            tmplCommonError,
		filepath.Join(commonRel, "domain", "Result.go"):           tmplCommonResult,
		filepath.Join(commonRel, "domain", "Paged.go"):            tmplCommonPaged,
		filepath.Join(commonRel, "domain", "SearchFilter.go"):     tmplCommonSearchFilter,
		filepath.Join(commonRel, "domain", "UUID.go"):             tmplCommonUUID,
		filepath.Join(commonRel, "presentation", "HttpHelper.go"): tmplCommonHttpHelper,
	}

	if spec.CQRS {
		files[filepath.Join(commonRel, "mediator", "Mediator.go")] = tmplCommonMediator
	}
	if spec.EventDriven {
		files[filepath.Join(commonRel, "eventbus", "EventBus.go")] = tmplCommonEventBus
	}
	if spec.Topology == arch.TopologyMicrokernel {
		files[filepath.Join("kernel", "Kernel.go")] = tmplMicrokernelCore
	}

	data := struct {
		CommonImport string
		httpSpec
	}{
		CommonImport: commonImport,
		httpSpec:     hs,
	}

	for rel, rawTmpl := range files {
		rendered, err := Render(rel, rawTmpl, data)
		if err != nil {
			return err
		}
		if err := w.WriteFile(rel, rendered, true); err != nil {
			return err
		}
	}
	return nil
}

const tmplCommonIDomainEvent = `package domain

import "time"

type IDomainEvent interface {
	ID() string
	OccurredOnUTC() time.Time
}
`

const tmplCommonEntity = `package domain

type Entity struct {
	domainEvents []IDomainEvent
}

func NewEntity() *Entity {
	return &Entity{
		domainEvents: []IDomainEvent{},
	}
}

func (e *Entity) DomainEvents() []IDomainEvent {
	eventsCopy := make([]IDomainEvent, len(e.domainEvents))
	copy(eventsCopy, e.domainEvents)
	return eventsCopy
}

func (e *Entity) ClearDomainEvents() {
	e.domainEvents = []IDomainEvent{}
}

func (e *Entity) Raise(event IDomainEvent) {
	e.domainEvents = append(e.domainEvents, event)
}
`

const tmplCommonError = `package domain

import "fmt"

type ErrorType int

const (
	ErrorFailure ErrorType = iota
	Validation
	Problem
	NotFound
	Conflict
)

type Error struct {
	Code        string
	Description string
	Type        ErrorType
}

func (e Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Description)
}

var None = Error{"", "", ErrorFailure}
var NullValue = Error{"General.Null", "Null value was provided", ErrorFailure}

func FailureError(code, description string) Error {
	return Error{code, description, ErrorFailure}
}

func ValidationError(code, description string) Error {
	return Error{code, description, Validation}
}

func NotFoundError(code, description string) Error {
	return Error{code, description, NotFound}
}

func ProblemError(code, description string) Error {
	return Error{code, description, Problem}
}

func ConflictError(code, description string) Error {
	return Error{code, description, Conflict}
}
`

const tmplCommonResult = `package domain

import "fmt"

type Result struct {
	IsSuccess bool
	Error     Error
}

func Success() Result {
	return Result{IsSuccess: true, Error: None}
}

func Failure(err Error) Result {
	return Result{IsSuccess: false, Error: err}
}

type ResultValue[T any] struct {
	Result
	Value T
}

func SuccessValue[T any](value T) ResultValue[T] {
	return ResultValue[T]{Result: Success(), Value: value}
}

func FailureValue[T any](err Error) ResultValue[T] {
	var zero T
	return ResultValue[T]{Result: Failure(err), Value: zero}
}

func (r ResultValue[T]) GetValue() (T, error) {
	if !r.IsSuccess {
		var zero T
		return zero, fmt.Errorf("cannot get value of failed result: %v", r.Error.Description)
	}
	return r.Value, nil
}
`

const tmplCommonPaged = `package domain

type Paged[T any] struct {
	Data        []T   ` + "`json:\"data\"`" + `
	Total       int64 ` + "`json:\"total\"`" + `
	CurrentPage int   ` + "`json:\"current_page\"`" + `
	TotalPages  int   ` + "`json:\"total_pages\"`" + `
}
`

const tmplCommonSearchFilter = `package domain

type SearchFilter struct {
	Field    string  ` + "`json:\"field\"`" + `
	Operator string  ` + "`json:\"operator\"`" + `
	Value    *string ` + "`json:\"value\"`" + `
}
`

const tmplCommonUUID = `package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

// NewUUID generates an RFC 4122 v4 UUID string without external dependencies.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ParseUUID validates canonical UUID format (8-4-4-4-12 hex).
func ParseUUID(s string) (string, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return "", fmt.Errorf("invalid uuid: %q", s)
	}
	raw := strings.ReplaceAll(s, "-", "")
	if _, err := hex.DecodeString(raw); err != nil {
		return "", fmt.Errorf("invalid uuid: %q", s)
	}
	return s, nil
}
`

const tmplCommonHttpHelper = `package presentation

import (
{{- if eq .Framework "stdlib"}}
	"encoding/json"
{{- end}}
	"errors"
	"net/http"
	"strings"

{{- if ne .Framework "stdlib"}}
	"{{.RouterImport}}"
{{- end}}

	commondomain "{{.CommonImport}}/domain"
)

type ErrorResponse struct {
	Code        string ` + "`json:\"code\"`" + `
	Description string ` + "`json:\"description\"`" + `
}

func ErrorStatus(err error) (int, ErrorResponse) {
	var derr commondomain.Error
	if errors.As(err, &derr) {
		status := http.StatusInternalServerError
		switch derr.Type {
		case commondomain.Validation:
			status = http.StatusBadRequest
		case commondomain.NotFound:
			status = http.StatusNotFound
		case commondomain.Conflict:
			status = http.StatusConflict
		case commondomain.Problem, commondomain.ErrorFailure:
			status = http.StatusBadRequest
		}
		return status, ErrorResponse{Code: derr.Code, Description: derr.Description}
	}
	return http.StatusInternalServerError, ErrorResponse{
		Code:        "InternalError",
		Description: err.Error(),
	}
}

{{- if eq .Framework "fiber"}}

func WriteJSON(c *fiber.Ctx, status int, payload any) error {
	return c.Status(status).JSON(payload)
}

func JsonUUID(c *fiber.Ctx, id string) error {
	return c.Status(http.StatusOK).JSON(fiber.Map{"uuid": id})
}

func HandleError(c *fiber.Ctx, err error) error {
	status, resp := ErrorStatus(err)
	return c.Status(status).JSON(resp)
}
{{- else if eq .Framework "gin"}}

func WriteJSON(c *gin.Context, status int, payload any) {
	c.JSON(status, payload)
}

func JsonUUID(c *gin.Context, id string) {
	c.JSON(http.StatusOK, gin.H{"uuid": id})
}

func HandleError(c *gin.Context, err error) {
	status, resp := ErrorStatus(err)
	c.JSON(status, resp)
}
{{- else if eq .Framework "echo"}}

func WriteJSON(c echo.Context, status int, payload any) error {
	return c.JSON(status, payload)
}

func JsonUUID(c echo.Context, id string) error {
	return c.JSON(http.StatusOK, map[string]string{"uuid": id})
}

func HandleError(c echo.Context, err error) error {
	status, resp := ErrorStatus(err)
	return c.JSON(status, resp)
}
{{- else}}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func JsonUUID(w http.ResponseWriter, id string) {
	WriteJSON(w, http.StatusOK, map[string]string{"uuid": id})
}

func HandleError(w http.ResponseWriter, err error) {
	status, resp := ErrorStatus(err)
	WriteJSON(w, status, resp)
}
{{- end}}

func ParseSearchFilters(raw string) []commondomain.SearchFilter {
	var filters []commondomain.SearchFilter
	if raw == "" {
		return filters
	}
	for _, p := range strings.Split(raw, ";") {
		tokens := strings.SplitN(p, ":", 3)
		if len(tokens) != 3 {
			continue
		}
		field := strings.TrimSpace(tokens[0])
		op := strings.TrimSpace(tokens[1])
		val := strings.TrimSpace(tokens[2])
		var ptr *string
		if val != "" && val != "null" {
			ptr = &val
		}
		filters = append(filters, commondomain.SearchFilter{
			Field:    field,
			Operator: op,
			Value:    ptr,
		})
	}
	return filters
}
`

const tmplCommonMediator = `package mediator

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	commondomain "{{.CommonImport}}/domain"
)

type RequestHandler[TReq any, TRes any] interface {
	Handle(ctx context.Context, req TReq) (TRes, error)
}

type validatorEntry struct {
	label string
	fn    func(any) error
}

var (
	mu         sync.RWMutex
	handlers   = map[reflect.Type]any{}
	validators = map[reflect.Type]validatorEntry{}
)

func RegisterRequestHandler[TReq any, TRes any](h RequestHandler[TReq, TRes]) {
	var zero TReq
	mu.Lock()
	defer mu.Unlock()
	handlers[reflect.TypeOf(zero)] = h
}

func RegisterValidation[TReq any](fn func(TReq) error, label string) {
	var zero TReq
	mu.Lock()
	defer mu.Unlock()
	validators[reflect.TypeOf(zero)] = validatorEntry{
		label: label,
		fn: func(req any) error {
			return fn(req.(TReq))
		},
	}
}

func Send[TReq any, TRes any](ctx context.Context, req TReq) (TRes, error) {
	var zero TRes
	t := reflect.TypeOf(req)

	mu.RLock()
	v, hasVal := validators[t]
	rawH, hasH := handlers[t]
	mu.RUnlock()

	if hasVal {
		if err := v.fn(req); err != nil {
			return zero, commondomain.ValidationError(v.label, err.Error())
		}
	}
	if !hasH {
		return zero, fmt.Errorf("no mediator handler registered for %T", req)
	}
	h, ok := rawH.(RequestHandler[TReq, TRes])
	if !ok {
		return zero, fmt.Errorf("handler type mismatch for %T", req)
	}
	return h.Handle(ctx, req)
}

func Reset() {
	mu.Lock()
	defer mu.Unlock()
	handlers = map[reflect.Type]any{}
	validators = map[reflect.Type]validatorEntry{}
}
`

const tmplCommonEventBus = `package eventbus

import (
	"context"
	"sync"
	"time"
)

type Event interface {
	EventName() string
	ID() string
	OccurredOnUTC() time.Time
}

type HandlerFunc func(ctx context.Context, ev Event) error

var (
	mu          sync.RWMutex
	subscribers = map[string][]HandlerFunc{}
)

func Subscribe(eventName string, fn HandlerFunc) {
	mu.Lock()
	defer mu.Unlock()
	subscribers[eventName] = append(subscribers[eventName], fn)
}

func Publish(ctx context.Context, ev Event) error {
	mu.RLock()
	list := make([]HandlerFunc, len(subscribers[ev.EventName()]))
	copy(list, subscribers[ev.EventName()])
	mu.RUnlock()

	for _, fn := range list {
		if err := fn(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}

func Reset() {
	mu.Lock()
	defer mu.Unlock()
	subscribers = map[string][]HandlerFunc{}
}
`

const tmplMicrokernelCore = `package kernel

import (
	"fmt"
	"sync"

	"{{.RouterImport}}"
)

type Plugin interface {
	Name() string
	Register(router {{.RouterType}}) error
}

type Kernel struct {
	mu      sync.RWMutex
	plugins []Plugin
}

func New() *Kernel {
	return &Kernel{}
}

func (k *Kernel) Use(p Plugin) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.plugins = append(k.plugins, p)
}

func (k *Kernel) Boot(router {{.RouterType}}) error {
	k.mu.RLock()
	list := make([]Plugin, len(k.plugins))
	copy(list, k.plugins)
	k.mu.RUnlock()

	for _, p := range list {
		if err := p.Register(router); err != nil {
			return fmt.Errorf("boot plugin %s: %w", p.Name(), err)
		}
	}
	return nil
}

func (k *Kernel) Plugins() []string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	names := make([]string, 0, len(k.plugins))
	for _, p := range k.plugins {
		names = append(names, p.Name())
	}
	return names
}
`
