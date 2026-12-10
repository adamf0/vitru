package cli

import "testing"

func TestParseArgs_UserExamples(t *testing.T) {
	t.Run("arch init with project", func(t *testing.T) {
		opts, err := ParseArgs([]string{"init", "--arch=modular,cqrs,ddd", "--project=example.com/myapp"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if opts.Command != "init" || opts.Arch != "modular,cqrs,ddd" || opts.Project != "example.com/myapp" {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("create domain with bare attribute=", func(t *testing.T) {
		opts, err := ParseArgs([]string{"--module=product", "--create-domain", "Product", "attribute=nama:string,ukuran:int"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if opts.Module != "product" || opts.CreateDomain != "Product" || opts.Attribute != "nama:string,ukuran:int" {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("create repo with init crud", func(t *testing.T) {
		opts, err := ParseArgs([]string{"--module=product", "--create-repo=Product", "--domain=Product", "--init=crud"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if opts.Module != "product" || opts.CreateRepo != "Product" || opts.Domain != "Product" || opts.Init != "crud" {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("create presentation", func(t *testing.T) {
		opts, err := ParseArgs([]string{"--module=product", "--create-presentation=http,cmd"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if opts.CreatePresentation != "http,cmd" {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("migrate preview and apply flags", func(t *testing.T) {
		opts, err := ParseArgs([]string{"migrate", "--arch=modular,cqrs", "--preview", "--out=plan.md"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if opts.Command != "migrate" || opts.Arch != "modular,cqrs" || !opts.Preview || opts.Out != "plan.md" {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("unknown flag fails", func(t *testing.T) {
		if _, err := ParseArgs([]string{"--bogus=1"}); err == nil {
			t.Fatal("expected error for unknown flag")
		}
	})
}
