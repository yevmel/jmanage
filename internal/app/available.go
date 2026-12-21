package app

import (
	"context"
	"fmt"
	"io"
	"strings"

	"jmanage/internal/config"
	"jmanage/internal/feed"
	"jmanage/internal/progress"
	"jmanage/internal/ui"
)

type listRunner func(context.Context, io.Reader, io.Writer, []ui.ListItem, ui.ListOptions) (ui.ListSelection, bool, error)

func (a *App) runAvailable(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: jmanage available")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cache := feed.Cache{URL: cfg.FeedURL, Path: cfg.CachePath()}
	var result feed.Result
	interactive := ui.Interactive(a.Stdin, a.Stdout)
	err = a.runTask(ctx, interactive, "Loading available JDKs", func(ctx context.Context, reporter progress.Reporter) error {
		var err error
		result, err = cache.Get(ctx, reporter)
		return err
	})
	if err != nil {
		return err
	}
	offers := feed.Compatible(result.Feed, cfg.Platform)
	items, options := makeOfferList(offers)
	return a.presentOffers(ctx, cfg, result.Warning, items, options, interactive, ui.RunList)
}

func (a *App) presentOffers(ctx context.Context, cfg config.Config, warning string, items []ui.ListItem, options ui.ListOptions, interactive bool, runner listRunner) error {
	options.Warning = warning
	a.printWarning(warning)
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
	if selection.Action != "enter" {
		return nil
	}
	offer, ok := selection.Item.Value.(feed.Offer)
	if !ok {
		return fmt.Errorf("selected list item has type %T, want feed.Offer", selection.Item.Value)
	}
	return a.installSelectedOffer(ctx, cfg, offer)
}

func makeOfferList(offers []feed.Offer) ([]ui.ListItem, ui.ListOptions) {
	items := make([]ui.ListItem, 0, len(offers))
	for _, offer := range offers {
		version := offer.Package.Version
		if version == "" {
			version = offer.JDK.Version
		}
		vendorProduct := strings.TrimSpace(offer.JDK.Vendor + " " + offer.JDK.Product)
		sdkName := offer.JDK.SuggestedSDKName
		if sdkName == "" {
			sdkName = offer.Package.InstallFolderName
		}
		items = append(items, ui.ListItem{
			Label:        offer.Label(),
			SearchText:   strings.ToLower(offer.SearchText()),
			Columns:      []string{version, offer.JDK.Vendor, offer.JDK.Product, offer.JDK.SuggestedSDKName},
			GroupLabel:   fmt.Sprintf("JDK %d", offer.JDK.VersionMajor),
			GroupColumns: []string{vendorProduct, version, sdkName},
			Value:        offer,
		})
	}
	return items, ui.ListOptions{
		Title:        "Available JDKs",
		EmptyText:    "No compatible JDKs found.",
		Footer:       "↑/↓ navigate  type to filter  enter install  esc quit",
		Columns:      []string{"VERSION", "VENDOR", "PRODUCT", "NAME"},
		EnterEnabled: true,
		Grouped:      true,
	}
}
