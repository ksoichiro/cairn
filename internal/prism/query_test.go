package prism

import (
	"slices"
	"testing"
	"time"
)

func ids(list []Instance) []string {
	out := make([]string, len(list))
	for i, inst := range list {
		out[i] = inst.ID
	}
	return out
}

func sampleInstances() []Instance {
	at := func(day int) time.Time { return time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC) }
	return []Instance{
		{ID: "fab", Name: "Fabric Fun", Group: "Mods", MinecraftVersion: "1.21.1", Loader: LoaderFabric, LastLaunch: at(10)},
		{ID: "neo", Name: "neo pack", Group: "mods", MinecraftVersion: "1.21", Loader: LoaderNeoForge, LastLaunch: at(15)},
		{ID: "old", Name: "Old Forge", MinecraftVersion: "1.12.2", Loader: LoaderForge},
		{ID: "van", Name: "Vanilla", MinecraftVersion: "1.20.1", LastLaunch: at(1)},
		{ID: "snap", Name: "Snapshot", MinecraftVersion: "1.21-pre1"},
	}
}

func TestParseLoader(t *testing.T) {
	for in, want := range map[string]Loader{
		"fabric":   LoaderFabric,
		"NeoForge": LoaderNeoForge,
		" quilt ":  LoaderQuilt,
		"vanilla":  LoaderNone,
	} {
		got, err := ParseLoader(in)
		if err != nil || got != want {
			t.Errorf("ParseLoader(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "rift", "none"} {
		if _, err := ParseLoader(in); err == nil {
			t.Errorf("ParseLoader(%q) succeeded, want error", in)
		}
	}
}

func TestFilter(t *testing.T) {
	fabric, vanilla := LoaderFabric, LoaderNone
	tests := []struct {
		name   string
		filter Filter
		want   []string
	}{
		{"zero matches all", Filter{}, []string{"fab", "neo", "old", "van", "snap"}},
		{"loader", Filter{Loader: &fabric}, []string{"fab"}},
		{"vanilla", Filter{Loader: &vanilla}, []string{"van", "snap"}},
		{"mc exact", Filter{MC: "1.21.1"}, []string{"fab"}},
		{"mc minor matches patches", Filter{MC: "1.21"}, []string{"fab", "neo"}},
		{"mc does not match longer number", Filter{MC: "1.2"}, nil},
		{"group case-insensitive", Filter{Group: "MODS"}, []string{"fab", "neo"}},
		{"name substring", Filter{Name: "FORGE"}, []string{"old"}},
		{"name matches id", Filter{Name: "nap"}, []string{"snap"}},
		{"combined", Filter{Group: "mods", MC: "1.21", Name: "neo"}, []string{"neo"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ids(tt.filter.Apply(sampleInstances()))
			if !slices.Equal(got, tt.want) && !(len(got) == 0 && len(tt.want) == 0) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilterApplyEmptyIsNotNil(t *testing.T) {
	// JSON output must be [] rather than null when nothing matches.
	if got := (Filter{Name: "nothing"}).Apply(sampleInstances()); got == nil {
		t.Error("Apply returned nil, want empty slice")
	}
}

func TestParseSortKey(t *testing.T) {
	for _, in := range []string{"last-launch", "name", "MC"} {
		if _, err := ParseSortKey(in); err != nil {
			t.Errorf("ParseSortKey(%q): %v", in, err)
		}
	}
	if _, err := ParseSortKey("size"); err == nil {
		t.Error("ParseSortKey(\"size\") succeeded, want error")
	}
}

func TestSortInstances(t *testing.T) {
	tests := []struct {
		key     SortKey
		reverse bool
		want    []string
	}{
		// Never-launched instances go last, ordered by name.
		{SortLastLaunch, false, []string{"neo", "fab", "van", "old", "snap"}},
		{SortLastLaunch, true, []string{"snap", "old", "van", "fab", "neo"}},
		{SortName, false, []string{"fab", "neo", "old", "snap", "van"}},
		// Newest first; a pre-release ranks below its release.
		{SortMC, false, []string{"fab", "neo", "snap", "van", "old"}},
		{SortMC, true, []string{"old", "van", "snap", "neo", "fab"}},
	}
	for _, tt := range tests {
		list := sampleInstances()
		SortInstances(list, tt.key, tt.reverse)
		if got := ids(list); !slices.Equal(got, tt.want) {
			t.Errorf("SortInstances(%s, reverse=%v) = %v, want %v", tt.key, tt.reverse, got, tt.want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.20.1", "1.20.1", 0},
		{"1.9", "1.10", -1},
		{"1.20", "1.20.1", -1},
		{"1.20-pre1", "1.20", -1},
		{"1.20-pre1", "1.20-pre2", -1},
		{"", "1.0", -1},
		{"24w14a", "1.20", -1},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := compareVersions(tt.b, tt.a); got != -tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.b, tt.a, got, -tt.want)
		}
	}
}
