package graph

import (
	"path"
	"strings"

	"github.com/andycondon/loremason/internal/registry"
)

// Dir is the folder in a workspace that holds every record.
const Dir = "graph"

// RecordPath returns where a record is kept, relative to the workspace:
// graph/<type's folder>/<id>.md.
func RecordPath(t *registry.Type, id string) string {
	return path.Join(Dir, t.Folder(), id+".md")
}

// folderOf returns the name of the folder a record file is in.
func folderOf(rel string) string { return path.Base(path.Dir(rel)) }

// idFromPath returns the ID a record file's name gives.
func idFromPath(rel string) string { return strings.TrimSuffix(path.Base(rel), ".md") }
