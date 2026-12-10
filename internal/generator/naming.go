package generator

import (
	"fmt"
	"go/token"
	"strings"
	"unicode"
)

func splitWords(s string) []string {
	var words []string
	var cur []rune
	runes := []rune(strings.TrimSpace(s))
	for i, r := range runes {
		if r == '_' || r == '-' || r == ' ' || r == '.' || r == '/' {
			if len(cur) > 0 {
				words = append(words, string(cur))
				cur = nil
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && len(cur) > 0 {
			prev := cur[len(cur)-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				words = append(words, string(cur))
				cur = nil
			}
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		words = append(words, string(cur))
	}
	return words
}

func ToPascal(s string) string {
	words := splitWords(s)
	var b strings.Builder
	for _, w := range words {
		if w == "" {
			continue
		}
		r := []rune(w)
		b.WriteRune(unicode.ToUpper(r[0]))
		if len(r) > 1 {
			b.WriteString(strings.ToLower(string(r[1:])))
		}
	}
	return b.String()
}

func ToCamel(s string) string {
	p := ToPascal(s)
	if p == "" {
		return ""
	}
	r := []rune(p)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func ToSnake(s string) string {
	words := splitWords(s)
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, "_")
}

func ToPkgName(s string) string {
	words := splitWords(s)
	return strings.ToLower(strings.Join(words, ""))
}

func Plural(s string) string {
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	if strings.HasSuffix(low, "s") || strings.HasSuffix(low, "x") || strings.HasSuffix(low, "z") ||
		strings.HasSuffix(low, "ch") || strings.HasSuffix(low, "sh") {
		return s + "es"
	}
	if len(s) > 1 && strings.HasSuffix(low, "y") {
		prev := low[len(low)-2]
		if !strings.ContainsRune("aeiou", rune(prev)) {
			return s[:len(s)-1] + "ies"
		}
	}
	return s + "s"
}

func ValidateIdent(name string) error {
	if name == "" {
		return fmt.Errorf("identifier cannot be empty")
	}
	if !token.IsIdentifier(name) || token.Lookup(name) != token.IDENT {
		return fmt.Errorf("invalid Go identifier %q", name)
	}
	return nil
}

func ValidateModuleName(name string) error {
	pkg := ToPkgName(name)
	if err := ValidateIdent(pkg); err != nil {
		return fmt.Errorf("invalid module name %q: must produce a valid Go package name", name)
	}
	return nil
}
