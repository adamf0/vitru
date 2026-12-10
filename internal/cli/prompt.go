package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type WizardInput struct {
	Project        string
	DefaultProject string
	Arch           string
	HTTP           string
}

type WizardResult struct {
	Project string
	Arch    string
	HTTP    string
}

// RunInitWizard interactively asks the user for missing init options (project, arch, HTTP framework).
func RunInitWizard(in io.Reader, out io.Writer, cur WizardInput) (WizardResult, error) {
	reader := bufio.NewReader(in)
	res := WizardResult{
		Project: strings.TrimSpace(cur.Project),
		Arch:    strings.TrimSpace(cur.Arch),
		HTTP:    strings.TrimSpace(cur.HTTP),
	}

	readLine := func(prompt string) (string, error) {
		fmt.Fprint(out, prompt)
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		if err == io.EOF && line == "" {
			return "", io.EOF
		}
		return strings.TrimSpace(line), nil
	}

	if res.Arch == "" && res.Project == "" {
		def := cur.DefaultProject
		if def == "" {
			def = "app"
		}
		ans, err := readLine(fmt.Sprintf("Nama project / Go module [default: %s]: ", def))
		if err != nil {
			return res, fmt.Errorf("init cancelled")
		}
		if ans == "" {
			res.Project = def
		} else {
			res.Project = ans
		}
	}

	if res.Arch == "" {
		fmt.Fprintln(out, "\nPilih arsitektur (boleh 1 saja atau gabung dengan koma):")
		fmt.Fprintln(out, "  Topology : modular, microservices, microkernel (opsional, default: flat)")
		fmt.Fprintln(out, "  Style    : ddd, hexagonal, onion (union), clean, vertical, n-tier, mvc")
		fmt.Fprintln(out, "  Modifier : cqrs, ddd, event-driven")
		fmt.Fprintln(out, "  Contoh   : mvc | hexagonal | modular,cqrs,ddd | microservices,event-driven")
		for {
			ans, err := readLine("Arsitektur [default: modular,cqrs,ddd]: ")
			if err != nil {
				return res, fmt.Errorf("init cancelled")
			}
			if ans == "" {
				ans = "modular,cqrs,ddd"
			}
			spec, err := arch.Parse(ans)
			if err != nil {
				fmt.Fprintf(out, "  ! %v\n", err)
				continue
			}
			res.Arch = strings.Join(spec.Raw, ",")
			break
		}
	} else {
		spec, err := arch.Parse(res.Arch)
		if err != nil {
			return res, err
		}
		res.Arch = strings.Join(spec.Raw, ",")
	}

	if res.HTTP == "" {
		fmt.Fprintln(out, "\nPerlu pakai HTTP framework?")
		fmt.Fprintln(out, "  1. Tidak (Go stdlib net/http - default, zero dependency)")
		fmt.Fprintln(out, "  2. Fiber (github.com/gofiber/fiber/v2)")
		fmt.Fprintln(out, "  3. Gin   (github.com/gin-gonic/gin)")
		fmt.Fprintln(out, "  4. Echo  (github.com/labstack/echo/v4)")
		for {
			ans, err := readLine("Pilih [1-4 atau stdlib/fiber/gin/echo] (default: 1): ")
			if err != nil {
				if err == io.EOF {
					res.HTTP = config.HTTPStdlib
					break
				}
				return res, fmt.Errorf("init cancelled")
			}
			fw, err := config.NormalizeHTTPFramework(ans)
			if err != nil {
				fmt.Fprintf(out, "  ! %v\n", err)
				continue
			}
			res.HTTP = fw
			break
		}
	} else {
		fw, err := config.NormalizeHTTPFramework(res.HTTP)
		if err != nil {
			return res, err
		}
		res.HTTP = fw
	}

	fmt.Fprintln(out)
	return res, nil
}
