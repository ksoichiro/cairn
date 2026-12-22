package prism

import (
	"context"
	"os"
	"strings"
)

// ModSources are the remote services AddMod can download from. Nil clients
// use the public APIs.
type ModSources struct {
	Modrinth   *ModrinthClient
	CurseForge *CurseForgeClient
}

// AddMod installs a mod from source: "modrinth:" or "curseforge:" followed by
// a slug or ID, or else the path of a local archive. It returns the installed
// file names. On error the names installed so far are still returned. Without
// a CurseForge key in sources, the key is read from the environment.
func AddMod(ctx context.Context, sources ModSources, dataDir, instanceID, source string) ([]string, error) {
	if slug, ok := strings.CutPrefix(source, "modrinth:"); ok {
		c := sources.Modrinth
		if c == nil {
			c = &ModrinthClient{}
		}
		return AddModrinth(ctx, c, dataDir, instanceID, slug)
	}
	if slug, ok := strings.CutPrefix(source, "curseforge:"); ok {
		var c CurseForgeClient
		if sources.CurseForge != nil {
			c = *sources.CurseForge
		}
		if c.APIKey == "" {
			c.APIKey = os.Getenv(CurseForgeKeyEnv)
		}
		return AddCurseForge(ctx, &c, dataDir, instanceID, slug)
	}
	name, err := AddModFile(dataDir, instanceID, source)
	if err != nil {
		return nil, err
	}
	return []string{name}, nil
}
