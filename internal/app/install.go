package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"jmanage/internal/config"
	"jmanage/internal/feed"
	"jmanage/internal/install"
	"jmanage/internal/progress"
	"jmanage/internal/ui"
	"jmanage/internal/versions"
)

func (a *App) installSelectedOffer(ctx context.Context, cfg config.Config, offer feed.Offer) error {
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	service := &install.Service{Store: store, Platform: cfg.Platform, StateDir: cfg.StateDir}
	var result install.Result
	version := offer.Package.Version
	if version == "" {
		version = offer.JDK.Version
	}
	name := offer.JDK.SuggestedSDKName
	if name == "" {
		name = offer.Package.InstallFolderName
	}
	title := fmt.Sprintf("Installing %s %s", name, version)
	err := a.runTask(ctx, ui.Interactive(a.Stdin, a.Stdout), title, func(ctx context.Context, reporter progress.Reporter) error {
		var err error
		result, err = service.Install(ctx, offer, reporter)
		return err
	})
	if err != nil {
		return err
	}
	javaHome, err := store.JavaHome(result.Metadata)
	if err != nil {
		return err
	}
	selected := false
	if _, err := store.Current(); errors.Is(err, versions.ErrNoCurrent) {
		if err := store.SetCurrent(result.Metadata.Name); err != nil {
			return fmt.Errorf("JDK %s was installed, but could not be selected: %w", result.Metadata.Name, err)
		}
		selected = true
	}
	if err := ensureShimLinks(cfg); err != nil {
		return fmt.Errorf("JDK %s was installed, but shims could not be updated: %w", result.Metadata.Name, err)
	}
	fmt.Fprintf(a.Stdout, "Installed %s\nJAVA_HOME: %s\n", result.Metadata.Name, filepath.Clean(javaHome))
	if selected {
		fmt.Fprintf(a.Stdout, "Current JDK set to %s\n", result.Metadata.Name)
	}
	return nil
}
