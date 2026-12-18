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

// CodeNotPluginFolder is the check that reports a marketplace entry whose source folder holds no plugin.json.
const CodeNotPluginFolder Code = "not-a-plugin-folder"

// notPluginFolders reports each entry whose source is a path to a folder that
// is missing or holds no .claude-plugin/plugin.json, at the entry's line.
func notPluginFolders(in Input) []Problem {
	var out []Problem
	for _, e := range in.Repo.Marketplace.Entries {
		if e.Source.IsPath() && e.Manifest == nil {
			out = append(out, problemAt(MarketplacePath, e.Line,
				"the %s plugin's source %s holds no %s", e.Name, e.Source.Written, ManifestPath))
		}
	}
	return out
}

// CodePluginNameMismatch is the check that reports a plugin.json naming its plugin other than the marketplace does.
const CodePluginNameMismatch Code = "plugin-name-mismatch"

// misnamedPlugins reports each entry whose plugin.json gives the plugin
// another name, at the entry's line. An entry or a plugin.json with no name
// is left to `claude plugin validate`.
func misnamedPlugins(in Input) []Problem {
	var out []Problem
	for _, e := range in.Repo.Marketplace.Entries {
		if e.Name != "" && e.Manifest != nil && e.Manifest.Name != "" && e.Manifest.Name != e.Name {
			out = append(out, problemAt(MarketplacePath, e.Line,
				"lists the plugin %s at %s, whose %s names it %s", e.Name, e.Source.Written, ManifestPath, e.Manifest.Name))
		}
	}
	return out
}
