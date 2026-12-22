// Package feed loads and queries the JetBrains JDK feed.
package feed

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const DefaultURL = "https://download.jetbrains.com/jdk/feed/v1/jdks.json"

// Feed is the top-level JetBrains response.
type Feed struct {
	JDKs []JDK `json:"jdks"`
}

// JDK describes one vendor build and its downloadable packages.
type JDK struct {
	Vendor             string    `json:"vendor"`
	Product            string    `json:"product"`
	Default            bool      `json:"default"`
	EOL                bool      `json:"eol"`
	VersionMajor       int       `json:"jdk_version_major"`
	Version            string    `json:"jdk_version"`
	SuggestedSDKName   string    `json:"suggested_sdk_name"`
	SharedIndexAliases []string  `json:"shared_index_aliases"`
	Packages           []Package `json:"packages"`
}

// Package describes a platform-specific archive.
type Package struct {
	OS                      string `json:"os"`
	Arch                    string `json:"arch"`
	Version                 string `json:"version"`
	URL                     string `json:"url"`
	PackageType             string `json:"package_type"`
	UnpackPrefixFilter      string `json:"unpack_prefix_filter"`
	PackageRootPrefix       string `json:"package_root_prefix"`
	PackageToJavaHomePrefix string `json:"package_to_java_home_prefix"`
	ArchiveFileName         string `json:"archive_file_name"`
	InstallFolderName       string `json:"install_folder_name"`
	ArchiveSize             int64  `json:"archive_size"`
	UnpackedSize            int64  `json:"unpacked_size"`
	SHA256                  string `json:"sha256"`
}

// Platform identifies a feed OS/architecture pair.
type Platform struct {
	OS   string
	Arch string
}

// Offer combines a JDK with one compatible package.
type Offer struct {
	JDK     JDK
	Package Package
}

// CurrentPlatform returns the feed platform for the running binary.
func CurrentPlatform() (Platform, error) {
	return PlatformFor(runtime.GOOS, runtime.GOARCH)
}

// PlatformFor maps Go platform names to JetBrains feed names.
func PlatformFor(goos, goarch string) (Platform, error) {
	platform := Platform{OS: goos, Arch: goarch}
	switch goos {
	case "darwin":
		platform.OS = "macOS"
	case "linux":
		platform.OS = "linux"
	case "windows":
		platform.OS = "windows"
	default:
		return Platform{}, fmt.Errorf("unsupported operating system %q", goos)
	}
	switch goarch {
	case "arm64":
		platform.Arch = "aarch64"
	case "amd64":
		platform.Arch = "x86_64"
	default:
		return Platform{}, fmt.Errorf("unsupported architecture %q", goarch)
	}
	return platform, nil
}

// Compatible flattens and sorts offers for a platform, newest first.
func Compatible(feed *Feed, platform Platform) []Offer {
	if feed == nil {
		return nil
	}
	var offers []Offer
	for _, jdk := range feed.JDKs {
		for _, pkg := range jdk.Packages {
			if pkg.OS == platform.OS && pkg.Arch == platform.Arch {
				offers = append(offers, Offer{JDK: jdk, Package: pkg})
			}
		}
	}
	sort.SliceStable(offers, func(i, j int) bool {
		if cmp := CompareVersions(offerVersion(offers[i]), offerVersion(offers[j])); cmp != 0 {
			return cmp > 0
		}
		left := offers[i].JDK.Vendor + "\x00" + offers[i].JDK.Product + "\x00" + offers[i].Package.URL
		right := offers[j].JDK.Vendor + "\x00" + offers[j].JDK.Product + "\x00" + offers[j].Package.URL
		return left < right
	})
	return offers
}

// Resolve finds an installation name, suggested SDK line, exact version, or alias.
func Resolve(feed *Feed, query string, platform Platform) (Offer, error) {
	offers := Compatible(feed, platform)
	query = strings.TrimSpace(query)
	if query == "" {
		return Offer{}, fmt.Errorf("JDK version must not be empty")
	}

	var folderMatches []Offer
	var suggestedMatches []Offer
	for _, offer := range offers {
		if offer.Package.InstallFolderName != "" && query == offer.Package.InstallFolderName {
			folderMatches = append(folderMatches, offer)
		}
		if strings.EqualFold(query, offer.JDK.SuggestedSDKName) {
			suggestedMatches = append(suggestedMatches, offer)
		}
	}
	if len(folderMatches) > 0 {
		return uniqueOfferLine(query, folderMatches)
	}
	if len(suggestedMatches) > 0 {
		return deduplicate(suggestedMatches)[0], nil
	}

	var exact []Offer
	for _, offer := range offers {
		if query == offerVersion(offer) || query == offer.JDK.Version {
			exact = append(exact, offer)
		}
	}
	if len(exact) > 0 {
		return uniqueOfferLine(query, exact)
	}

	var matches []Offer
	for _, offer := range offers {
		if strconv.Itoa(offer.JDK.VersionMajor) == query {
			matches = append(matches, offer)
			continue
		}
		for _, alias := range offer.JDK.SharedIndexAliases {
			if strings.EqualFold(query, alias) {
				matches = append(matches, offer)
				break
			}
		}
	}
	if len(matches) == 0 {
		return Offer{}, fmt.Errorf("no JDK matching %q is available for %s/%s", query, platform.OS, platform.Arch)
	}
	return uniqueOfferLine(query, matches)
}

// SearchText returns the fields used by interactive filtering.
func (o Offer) SearchText() string {
	return strings.ToLower(strings.Join([]string{
		o.JDK.Vendor,
		o.JDK.Product,
		offerVersion(o),
		o.JDK.SuggestedSDKName,
		strings.Join(o.JDK.SharedIndexAliases, " "),
	}, " "))
}

// Label returns a vendor-first, human-readable offer label.
func (o Offer) Label() string {
	version := offerVersion(o)
	name := o.JDK.SuggestedSDKName
	if name == "" {
		name = o.Package.InstallFolderName
	}
	vendorProduct := strings.TrimSpace(o.JDK.Vendor + " " + o.JDK.Product)
	return fmt.Sprintf("%s  %s  %s", vendorProduct, version, name)
}

func offerVersion(offer Offer) string {
	if offer.Package.Version != "" {
		return offer.Package.Version
	}
	return offer.JDK.Version
}

func uniqueOfferLine(query string, offers []Offer) (Offer, error) {
	offers = deduplicate(offers)
	first := offers[0]
	key := offerLineKey(first)
	var options []string
	seenOptions := make(map[string]bool)
	for _, offer := range offers {
		if offerLineKey(offer) != key {
			label := offer.JDK.SuggestedSDKName + " " + offerVersion(offer)
			if !seenOptions[label] && len(options) < 5 {
				options = append(options, strings.TrimSpace(label))
				seenOptions[label] = true
			}
		}
	}
	if len(options) > 0 {
		return Offer{}, fmt.Errorf("JDK query %q is ambiguous; use a suggested SDK name from jmanage available (%s)", query, strings.Join(options, ", "))
	}
	return first, nil
}

func offerLineKey(offer Offer) string {
	if offer.JDK.SuggestedSDKName != "" {
		return "name:" + strings.ToLower(offer.JDK.SuggestedSDKName)
	}
	return "vendor:" + strings.ToLower(offer.JDK.Vendor) + "\x00product:" + strings.ToLower(offer.JDK.Product)
}

func deduplicate(offers []Offer) []Offer {
	seen := make(map[string]bool, len(offers))
	result := make([]Offer, 0, len(offers))
	for _, offer := range offers {
		key := offer.Package.URL
		if key == "" {
			key = offer.Package.InstallFolderName + "\x00" + offerVersion(offer)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, offer)
	}
	return result
}

// CompareVersions compares dotted numeric versions, returning -1, 0, or 1.
func CompareVersions(left, right string) int {
	leftParts := versionParts(left)
	rightParts := versionParts(right)
	for i := 0; i < len(leftParts) || i < len(rightParts); i++ {
		var a, b uint64
		if i < len(leftParts) {
			a = leftParts[i]
		}
		if i < len(rightParts) {
			b = rightParts[i]
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
	}
	return strings.Compare(left, right)
}

func versionParts(version string) []uint64 {
	var parts []uint64
	for _, field := range strings.FieldsFunc(version, func(r rune) bool { return !unicode.IsDigit(r) }) {
		value, err := strconv.ParseUint(field, 10, 64)
		if err == nil {
			parts = append(parts, value)
		}
	}
	return parts
}
