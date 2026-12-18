package pluginlint

import "path"

// CodeUnlistedPlugin is the check that reports a plugin folder the marketplace doesn't list.
const CodeUnlistedPlugin Code = "unlisted-plugin"

// unlistedPlugins reports each plugin folder in the repo, outside hidden
// folders, that no marketplace entry's source names, at line 1 of the
// folder's plugin.json.
func unlistedPlugins(in Input) []Problem {
	listed := map[string]bool{}
	for _, e := range in.Repo.Marketplace.Entries {
		if e.Source.IsPath() {
			listed[e.Source.Dir] = true
		}
	}
	var out []Problem
	for _, dir := range in.Repo.Folders {
		if !listed[dir] {
			out = append(out, problemAt(path.Join(dir, ManifestPath), 1,
				"the plugin folder %s isn't listed in %s", dir, MarketplacePath))
		}
	}
	return out
}
