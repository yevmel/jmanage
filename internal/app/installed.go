package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"jmanage/internal/config"
	"jmanage/internal/ui"
	"jmanage/internal/versions"
)

func (a *App) runInstalled(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: jmanage installed")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	installed, err := store.List()
	if err != nil {
		return err
	}
	currentName := ""
	data, err := os.ReadFile(cfg.CurrentPath())
	if err == nil {
		currentName = strings.TrimSpace(string(data))
	} else if !os.IsNotExist(err) {
		return err
	}
	items, options, err := makeInstalledList(store, installed, currentName)
	if err != nil {
		return err
	}
	return a.presentInstalled(ctx, cfg, store, items, options, ui.Interactive(a.Stdin, a.Stdout), ui.RunList)
}

func (a *App) presentInstalled(ctx context.Context, cfg config.Config, store *versions.Store, items []ui.ListItem, options ui.ListOptions, interactive bool, runner listRunner) error {
	if !interactive {
		return ui.WriteList(a.Stdout, items, options)
	}
	if runner == nil {
		return fmt.Errorf("list runner must not be nil")
	}
	selection, selected, err := runner(ctx, a.Stdin, a.Stdout, items, options)
	if err != nil || !selected {
		return err
	}
	if selection.Action != "enter" && selection.Action != "delete" {
		return nil
	}
	metadata, ok := selection.Item.Value.(versions.Metadata)
	if !ok {
		return fmt.Errorf("selected list item has type %T, want versions.Metadata", selection.Item.Value)
	}

	switch selection.Action {
	case "enter":
		if err := store.SetCurrent(metadata.Name); err != nil {
			return err
		}
		if err := ensureShimLinks(cfg); err != nil {
			return fmt.Errorf("JDK %s was selected, but shims could not be updated: %w", metadata.Name, err)
		}
		_, err = fmt.Fprintf(a.Stdout, "Current JDK set to %s\n", metadata.Name)
		return err
	case "delete":
		removed, err := store.Remove(metadata.Name)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(a.Stdout, "Uninstalled %s\n", removed.Name)
		return err
	default:
		return nil
	}
}

func makeInstalledList(store *versions.Store, installed []versions.Metadata, currentName string) ([]ui.ListItem, ui.ListOptions, error) {
	items := make([]ui.ListItem, 0, len(installed))
	for _, metadata := range installed {
		javaHome, err := store.JavaHome(metadata)
		if err != nil {
			return nil, ui.ListOptions{}, err
		}
		isCurrent := metadata.Name == currentName
		current := ""
		if isCurrent {
			current = "*"
		}
		searchText := strings.ToLower(strings.Join([]string{
			metadata.Name,
			metadata.Version,
			strconv.Itoa(metadata.VersionMajor),
			metadata.Vendor,
			metadata.Product,
			metadata.SuggestedName,
			strings.Join(metadata.Aliases, " "),
		}, " "))
		vendorProduct := strings.TrimSpace(metadata.Vendor + " " + metadata.Product)
		sdkName := metadata.SuggestedName
		if sdkName == "" {
			sdkName = metadata.Name
		}
		items = append(items, ui.ListItem{
			Label:        fmt.Sprintf("%s  %s  %s", vendorProduct, metadata.Version, sdkName),
			SearchText:   searchText,
			Columns:      []string{current, metadata.Name, metadata.Version, metadata.Vendor, metadata.Product, javaHome},
			GroupLabel:   fmt.Sprintf("JDK %d", metadata.VersionMajor),
			GroupColumns: []string{vendorProduct, metadata.Version, sdkName},
			Highlight:    isCurrent,
			Value:        metadata,
		})
	}
	return items, ui.ListOptions{
		Title:         "Installed JDKs",
		EmptyText:     "No JDKs installed.",
		Footer:        "↑/↓ move  filter  enter select  del uninstall  * current  esc quit",
		Columns:       []string{"CURRENT", "NAME", "VERSION", "VENDOR", "PRODUCT", "JAVA_HOME"},
		EnterEnabled:  true,
		DeleteEnabled: true,
		Grouped:       true,
	}, nil
}
