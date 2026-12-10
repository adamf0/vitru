package serve

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
	"github.com/adamf0/vitru/internal/generator"
)

type Options struct {
	Dir    string
	Module string
	Addr   string
	Port   string
}

func ResolveAddr(addr, port string) (string, error) {
	addr = strings.TrimSpace(addr)
	port = strings.TrimSpace(port)

	if port != "" {
		pNum, err := strconv.Atoi(port)
		if err != nil || pNum < 1 || pNum > 65535 {
			return "", fmt.Errorf("invalid --port %q (must be 1-65535)", port)
		}
	}

	if addr == "" {
		if port == "" {
			return ":8080", nil
		}
		return ":" + port, nil
	}

	// If addr already has host:port (or :port), validate its port and allow --port to override it.
	if host, existingPort, err := net.SplitHostPort(addr); err == nil {
		if port != "" {
			existingPort = port
		}
		if existingPort == "" {
			existingPort = "8080"
		}
		pNum, perr := strconv.Atoi(existingPort)
		if perr != nil || pNum < 1 || pNum > 65535 {
			return "", fmt.Errorf("invalid port %q in --addr %q (must be 1-65535)", existingPort, addr)
		}
		if host == "" {
			return ":" + existingPort, nil
		}
		return net.JoinHostPort(host, existingPort), nil
	}

	// Host-only addr (e.g. "127.0.0.1", "localhost", "::1")
	if port == "" {
		port = "8080"
	}
	return net.JoinHostPort(addr, port), nil
}

func ResolveTarget(dir string, cfg *config.ProjectConfig, spec arch.Spec, rawModule string) (string, error) {
	if spec.Topology != arch.TopologyMicroservices {
		if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
			return "", fmt.Errorf("main.go not found in %s", dir)
		}
		return ".", nil
	}

	if strings.TrimSpace(rawModule) != "" {
		mod := generator.ToPkgName(rawModule)
		mainPath := filepath.Join(dir, "services", mod, "cmd", "http", "main.go")
		if _, err := os.Stat(mainPath); err != nil {
			return "", fmt.Errorf("HTTP entrypoint not found for service %q (%s); run: vitru --module=%s --create-presentation=http", mod, filepath.ToSlash(filepath.Join("services", mod, "cmd", "http", "main.go")), mod)
		}
		return "./" + filepath.ToSlash(filepath.Join("services", mod, "cmd", "http")), nil
	}

	var candidates []string
	for _, m := range cfg.Modules {
		mainPath := filepath.Join(dir, "services", m.Name, "cmd", "http", "main.go")
		if _, err := os.Stat(mainPath); err == nil {
			candidates = append(candidates, m.Name)
		}
	}
	switch len(candidates) {
	case 0:
		return "", fmt.Errorf("no microservice HTTP entrypoint found; run: vitru --module=<name> --init=crud")
	case 1:
		return "./" + filepath.ToSlash(filepath.Join("services", candidates[0], "cmd", "http")), nil
	default:
		return "", fmt.Errorf("multiple microservices found (%s); specify one with: vitru serve --module=<name>", strings.Join(candidates, ", "))
	}
}

func Run(opts Options) error {
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return err
	}
	syncRes, err := generator.SyncProject(generator.SyncOptions{
		Dir:    absDir,
		Module: opts.Module,
	})
	if err != nil {
		return err
	}
	for _, warn := range syncRes.Warnings {
		fmt.Fprintf(os.Stderr, "sync warning: %s\n", warn)
	}
	if syncRes.Changed || syncRes.SwaggerRefreshed {
		fmt.Printf("Synced %s (%s)\n", config.FileName, syncRes.Summary())
	}

	cfg, err := config.Load(absDir)
	if err != nil {
		return err
	}
	spec, err := arch.Parse(strings.Join(cfg.Arch, ","))
	if err != nil {
		return err
	}
	bindAddr, err := ResolveAddr(opts.Addr, opts.Port)
	if err != nil {
		return err
	}
	target, err := ResolveTarget(absDir, cfg, spec, opts.Module)
	if err != nil {
		return err
	}

	// Auto-run `go mod tidy` once when using an external HTTP framework and go.sum is missing.
	if fw := cfg.HTTPFramework(); fw != config.HTTPStdlib {
		if _, err := os.Stat(filepath.Join(absDir, "go.sum")); os.IsNotExist(err) {
			fmt.Printf("Installing %s dependencies (go mod tidy)...\n", fw)
			tidy := exec.Command("go", "mod", "tidy")
			tidy.Dir = absDir
			tidy.Stdout = os.Stdout
			tidy.Stderr = os.Stderr
			if err := tidy.Run(); err != nil {
				return fmt.Errorf("go mod tidy failed: %w", err)
			}
		}
	}

	// Build into a temporary binary so Ctrl+C / SIGTERM cleanly stops the server itself
	// without leaving an orphaned grandchild process (a common pitfall with `go run`).
	tmpDir, err := os.MkdirTemp("", "vitru-serve-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	binPath := filepath.Join(tmpDir, "server")
	buildCmd := exec.Command("go", "build", "-o", binPath, target)
	buildCmd.Dir = absDir
	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	if err := buildCmd.Run(); err != nil {
		return fmt.Errorf("build server failed: %w", err)
	}

	fmt.Printf("Vitru serving %s (%s | %s) on %s (target: %s)\n",
		cfg.Project, strings.Join(cfg.Arch, ","), cfg.HTTPFramework(), bindAddr, target)

	cmd := exec.Command(binPath)
	cmd.Dir = absDir
	cmd.Env = append(os.Environ(), "ADDR="+bindAddr)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case sig := <-sigCh:
		_ = cmd.Process.Signal(sig)
		<-done
		return nil
	case err := <-done:
		return err
	}
}
