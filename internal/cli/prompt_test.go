package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunInitWizard_InteractiveChoices(t *testing.T) {
	t.Run("full interactive prompt with retry on invalid arch", func(t *testing.T) {
		in := strings.NewReader("example.com/toko\ninvalidarch\nmvc\n2\n")
		var out bytes.Buffer

		res, err := RunInitWizard(in, &out, WizardInput{DefaultProject: "toko"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Project != "example.com/toko" || res.Arch != "mvc" || res.HTTP != "fiber" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if !strings.Contains(out.String(), "Perlu pakai HTTP framework?") {
			t.Fatalf("missing framework prompt:\n%s", out.String())
		}
	})

	t.Run("press enter uses defaults", func(t *testing.T) {
		in := strings.NewReader("\n\n\n")
		var out bytes.Buffer

		res, err := RunInitWizard(in, &out, WizardInput{DefaultProject: "myapp"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Project != "myapp" || res.Arch != "modular,cqrs,ddd" || res.HTTP != "stdlib" {
			t.Fatalf("unexpected defaults: %+v", res)
		}
	})

	t.Run("arch preset asks only framework", func(t *testing.T) {
		in := strings.NewReader("echo\n")
		var out bytes.Buffer

		res, err := RunInitWizard(in, &out, WizardInput{Arch: "hexagonal", Project: "example.com/hex"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Arch != "hexagonal" || res.HTTP != "echo" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if strings.Contains(out.String(), "Pilih arsitektur") {
			t.Fatalf("should not re-prompt arch when preset")
		}
	})
}
