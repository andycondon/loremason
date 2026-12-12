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

// MovedPath returns where a file belongs: RecordPath for its type (from its
// ID) and ID, whichever folder it is in. It differs from f.Path for a file in
// a former folder (File.InFormerFolder), and also for a misplaced one, such as
// graph/task/dec_x.md, so a caller that moves files to it checks first that
// the file is in its type's former folder (File.InFormerFolder).
func MovedPath(f *File) string { return RecordPath(f.Type, f.Node.ID) }

// folderOf returns the name of the folder a record file is in.
func folderOf(rel string) string { return path.Base(path.Dir(rel)) }

// idFromPath returns the ID a record file's name gives.
func idFromPath(rel string) string { return strings.TrimSuffix(path.Base(rel), ".md") }
