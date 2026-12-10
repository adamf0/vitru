package generator

import (
	"fmt"
	"strings"

	"github.com/adamf0/vitru/internal/config"
)

var allowedTypes = map[string]string{
	"string":    "string",
	"str":       "string",
	"int":       "int",
	"int64":     "int64",
	"uint":      "uint",
	"float":     "float64",
	"float64":   "float64",
	"bool":      "bool",
	"boolean":   "bool",
	"time":      "time.Time",
	"datetime":  "time.Time",
	"time.time": "time.Time",
}

var reservedAttrNames = map[string]bool{
	"id":     true,
	"uuid":   true,
	"entity": true,
}

// AttrView enriches config.Attribute with template-ready names and sample values.
type AttrView struct {
	Pascal     string
	Camel      string
	Snake      string
	Type       string
	IsString   bool
	IsTime     bool
	SampleExpr string
	UpdateExpr string
}

func ParseAttributes(raw string) ([]config.Attribute, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	seen := map[string]bool{}
	var attrs []config.Attribute
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		namePart := part
		typePart := "string"
		if idx := strings.IndexByte(part, ':'); idx >= 0 {
			namePart = strings.TrimSpace(part[:idx])
			typePart = strings.TrimSpace(part[idx+1:])
		}

		pascal := ToPascal(namePart)
		if err := ValidateIdent(pascal); err != nil {
			return nil, fmt.Errorf("invalid attribute %q (expected name or name:type, e.g. nama:string,jumlah:int)", part)
		}
		if reservedAttrNames[strings.ToLower(pascal)] {
			return nil, fmt.Errorf("attribute %q is reserved (automatically included in entity)", namePart)
		}
		if seen[pascal] {
			return nil, fmt.Errorf("duplicate attribute %q", namePart)
		}

		goType, ok := allowedTypes[strings.ToLower(typePart)]
		if !ok {
			return nil, fmt.Errorf("unsupported attribute type %q for %q (supported: string, int, int64, uint, float64, bool, time.Time)", typePart, namePart)
		}

		seen[pascal] = true
		attrs = append(attrs, config.Attribute{Name: pascal, Type: goType})
	}
	return attrs, nil
}

func BuildAttrViews(attrs []config.Attribute) []AttrView {
	out := make([]AttrView, 0, len(attrs))
	for _, a := range attrs {
		v := AttrView{
			Pascal:   ToPascal(a.Name),
			Camel:    ToCamel(a.Name),
			Snake:    ToSnake(a.Name),
			Type:     a.Type,
			IsString: a.Type == "string",
			IsTime:   a.Type == "time.Time",
		}
		switch a.Type {
		case "string":
			v.SampleExpr = fmt.Sprintf("%q", "sample-"+v.Snake)
			v.UpdateExpr = fmt.Sprintf("%q", "updated-"+v.Snake)
		case "int":
			v.SampleExpr = "1"
			v.UpdateExpr = "2"
		case "int64":
			v.SampleExpr = "int64(1)"
			v.UpdateExpr = "int64(2)"
		case "uint":
			v.SampleExpr = "uint(1)"
			v.UpdateExpr = "uint(2)"
		case "float64":
			v.SampleExpr = "1.5"
			v.UpdateExpr = "2.5"
		case "bool":
			v.SampleExpr = "true"
			v.UpdateExpr = "false"
		case "time.Time":
			v.SampleExpr = "time.Now().UTC()"
			v.UpdateExpr = "time.Now().UTC().Add(time.Hour)"
		default:
			v.SampleExpr = `""`
			v.UpdateExpr = `""`
		}
		out = append(out, v)
	}
	return out
}

func AttrsNeedTime(attrs []AttrView) bool {
	for _, a := range attrs {
		if a.IsTime {
			return true
		}
	}
	return false
}

func AttrsNeedStrconv(attrs []AttrView) bool {
	for _, a := range attrs {
		if a.Type == "int" || a.Type == "int64" || a.Type == "uint" || a.Type == "float64" || a.Type == "bool" {
			return true
		}
	}
	return false
}
