package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jmanage/internal/config"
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

	fmt.Fprintf(a.Stdout, "# Add jmanage shims directory to PATH\n")
	fmt.Fprintf(a.Stdout, "# Add this to your ~/.bashrc or ~/.zshrc:\n\n")
	fmt.Fprintf(a.Stdout, "export PATH=\"%s:$PATH\"\n", shellPath(home, shimsDir))
	return nil
}

var doubleQuoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")

// shellPath formats path for use inside double quotes, relative to $HOME where possible.
func shellPath(home, path string) string {
	if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
		return "$HOME/" + doubleQuoteEscaper.Replace(rel)
	}
	return doubleQuoteEscaper.Replace(path)
}
