package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"jmanage/internal/config"
	"jmanage/internal/platform"
)

func (a *App) runEnv(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: jmanage env")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	shimsDir, err := filepath.Abs(cfg.ShimsDir)
	if err != nil {
		return err
	}
	if platform.IsWindows(runtime.GOOS) {
		fmt.Fprintf(a.Stdout, "# Add jmanage shims directory to PATH\n")
		fmt.Fprintf(a.Stdout, "# PowerShell:\n")
		fmt.Fprintf(a.Stdout, "$env:Path = %s + ';' + $env:Path\n\n", powershellQuote(shimsDir))
		fmt.Fprintf(a.Stdout, "# Command Prompt (batch):\n")
		fmt.Fprintf(a.Stdout, "set \"PATH=%s;%%PATH%%\"\n", strings.ReplaceAll(shimsDir, "%", "%%"))
		return nil
	}

	fmt.Fprintf(a.Stdout, "# Add jmanage shims directory to PATH\n")
	fmt.Fprintf(a.Stdout, "# Add this to your ~/.bashrc or ~/.zshrc:\n\n")
	fmt.Fprintf(a.Stdout, "export PATH=\"%s:$PATH\"\n", shellPath(home, shimsDir))
	return nil
}

var doubleQuoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")

// shellPath formats path for use inside double quotes, relative to $HOME where possible.
func shellPath(home, path string) string {
	if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
		return "$HOME/" + doubleQuoteEscaper.Replace(filepath.ToSlash(rel))
	}
	return doubleQuoteEscaper.Replace(path)
}

func powershellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
