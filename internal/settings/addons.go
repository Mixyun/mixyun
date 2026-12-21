package settings

import (
	"slices"
	"strings"
)

// LegacyRegistryURL is the upstream community registry that older Mixyun
// versions used as their default. It is kept only to recognize and migrate
// that old default; a self-hosted default is chosen separately.
const LegacyRegistryURL = "https://raw.githubusercontent.com/fzn0x/mixmusic/main/community/registry-2.json"

// MarketplaceBaseURL serves the official index and its plugin files.
const MarketplaceBaseURL = "https://mixyun-market.shizuku11451.workers.dev/"
const DefaultRegistryURL = MarketplaceBaseURL + "registry.json"

// GitHubRegistryBaseURL also serves the frozen community registries.
const GitHubRegistryBaseURL = "https://raw.githubusercontent.com/Mixyun/plugins/main/"
const GitHubRegistryURL = GitHubRegistryBaseURL + "registry.json"

// PersonalRegistryURL identifies installs made before the organization transfer.
const PersonalRegistryURL = "https://raw.githubusercontent.com/Shizuku11451/mixyun-plugins/main/registry.json"

// MarketplaceRepoURL is the repository of the community marketplace.
const MarketplaceRepoURL = "https://github.com/Mixyun/plugins"

// MarketplaceShareURL tells how to share an add-on with the marketplace.
const MarketplaceShareURL = MarketplaceRepoURL + "/blob/main/README.md"

// WebRegistryURL is the registry of the add-ons of the web interface,
// which the versions of MixMusic before its own interface read, and kept
// in their settings.
const WebRegistryURL = "https://raw.githubusercontent.com/fzn0x/mixmusic/main/community/registry.json"

// Addons are the plugins that run, and where more come from.
type Addons struct {
	// EnabledPlugins are the IDs of the plugins that run.
	EnabledPlugins []string `json:"enabledPlugins"`
	// RegistryURL is the address of the community registry of themes and
	// plugins. An HTTPS URL chosen by the user is preserved as written, not
	// replaced by another registry when it cannot be read.
	RegistryURL string `json:"registryUrl"`
	// RegistryOff turns the remote marketplace off without removing installed
	// add-ons, their storage or the saved registry address.
	RegistryOff bool `json:"registryOff"`
}

// defaultAddons are the add-ons of a new install: no plugin runs.
func defaultAddons() Addons {
	var a Addons
	a.EnabledPlugins = []string{}
	a.RegistryURL = DefaultRegistryURL
	return a
}

// clean is a with each plugin once, and d's registry in place of one that
// isn't on HTTPS, or is the web interface's.
func (a Addons) clean(d Addons) Addons {
	plugins := []string{}
	for _, id := range a.EnabledPlugins {
		if ValidID(id) && !slices.Contains(plugins, id) {
			plugins = append(plugins, id)
		}
	}
	a.EnabledPlugins = plugins
	a.RegistryURL = strings.TrimSpace(a.RegistryURL)
	switch a.RegistryURL {
	case "":
		a.RegistryURL = d.RegistryURL
	case WebRegistryURL, GitHubRegistryURL, PersonalRegistryURL:
		a.RegistryURL = d.RegistryURL
	case LegacyRegistryURL:
		// The old default follows a new default, while any address the
		// user chose stays theirs even when it is not reachable or valid.
		if d.RegistryURL != LegacyRegistryURL {
			a.RegistryURL = d.RegistryURL
		}
	}
	return a
}
