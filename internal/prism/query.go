package prism

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// LoaderVanilla is the filter name that selects instances without a loader.
const LoaderVanilla = "vanilla"

// ParseLoader turns a loader name given by a user ("fabric", "vanilla", ...)
// into a Loader. Matching is case-insensitive.
func ParseLoader(s string) (Loader, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == LoaderVanilla {
		return LoaderNone, nil
	}
	for _, l := range loaderUIDs {
		if string(l.loader) == s {
			return l.loader, nil
		}
	}
	return LoaderNone, fmt.Errorf("unknown loader %q (want vanilla, fabric, forge, neoforge, quilt or liteloader)", s)
}

// Filter selects instances. Zero-value fields match everything.
type Filter struct {
	// Loader, when set, keeps instances with exactly this loader
	// (LoaderNone keeps vanilla instances).
	Loader *Loader
	// MC keeps instances whose Minecraft version equals MC or is a
	// patch release of it ("1.20" matches "1.20" and "1.20.1").
	MC string
	// Group keeps instances in this group (case-insensitive).
	Group string
	// Name keeps instances whose name or ID contains Name (case-insensitive).
	Name string
}

// Match reports whether inst passes the filter.
func (f Filter) Match(inst Instance) bool {
	if f.Loader != nil && inst.Loader != *f.Loader {
		return false
	}
	if f.MC != "" && inst.MinecraftVersion != f.MC && !strings.HasPrefix(inst.MinecraftVersion, f.MC+".") {
		return false
	}
	if f.Group != "" && !strings.EqualFold(inst.Group, f.Group) {
		return false
	}
	if f.Name != "" {
		q := strings.ToLower(f.Name)
		if !strings.Contains(strings.ToLower(inst.Name), q) && !strings.Contains(strings.ToLower(inst.ID), q) {
			return false
		}
	}
	return true
}

// Apply returns the instances of list that pass the filter, keeping order.
func (f Filter) Apply(list []Instance) []Instance {
	out := []Instance{}
	for _, inst := range list {
		if f.Match(inst) {
			out = append(out, inst)
		}
	}
	return out
}

// SortKey names an instance ordering.
type SortKey string

// Sort keys.
const (
	// SortLastLaunch puts the most recently launched first; never-launched
	// instances come last.
	SortLastLaunch SortKey = "last-launch"
	// SortName orders by display name, case-insensitive.
	SortName SortKey = "name"
	// SortMC puts the newest Minecraft version first.
	SortMC SortKey = "mc"
)

// ParseSortKey validates a sort key given by a user.
func ParseSortKey(s string) (SortKey, error) {
	switch k := SortKey(strings.ToLower(strings.TrimSpace(s))); k {
	case SortLastLaunch, SortName, SortMC:
		return k, nil
	}
	return "", fmt.Errorf("unknown sort key %q (want last-launch, name or mc)", s)
}

// SortInstances sorts list in place by key. Ties are broken by name, then ID,
// so the order is stable across runs. reverse flips the whole order.
func SortInstances(list []Instance, key SortKey, reverse bool) {
	byName := func(a, b Instance) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	}
	var cmp func(a, b Instance) int
	switch key {
	case SortName:
		cmp = byName
	case SortMC:
		cmp = func(a, b Instance) int {
			if c := compareVersions(b.MinecraftVersion, a.MinecraftVersion); c != 0 {
				return c
			}
			return byName(a, b)
		}
	default:
		cmp = func(a, b Instance) int {
			switch {
			case a.LastLaunch.After(b.LastLaunch):
				return -1
			case a.LastLaunch.Before(b.LastLaunch):
				return 1
			}
			return byName(a, b)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		c := cmp(list[i], list[j])
		if reverse {
			return c > 0
		}
		return c < 0
	})
}

// compareVersions compares version strings such as "1.20.1" segment by
// segment. Numeric segments compare as numbers and rank above non-numeric
// ones; other segments compare as text. An empty version is the lowest.
func compareVersions(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return -1
	}
	if b == "" {
		return 1
	}
	as, bs := splitVersion(a), splitVersion(b)
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aErr := strconv.Atoi(as[i])
		bn, bErr := strconv.Atoi(bs[i])
		switch {
		case aErr == nil && bErr == nil:
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
		case aErr == nil:
			return 1
		case bErr == nil:
			return -1
		default:
			if c := strings.Compare(as[i], bs[i]); c != 0 {
				return c
			}
		}
	}
	// One is a prefix of the other. A numeric extra segment is a later patch
	// ("1.20" < "1.20.1"); a text one is a pre-release ("1.20-pre1" < "1.20").
	switch {
	case len(as) < len(bs):
		if _, err := strconv.Atoi(bs[len(as)]); err == nil {
			return -1
		}
		return 1
	case len(as) > len(bs):
		if _, err := strconv.Atoi(as[len(bs)]); err == nil {
			return 1
		}
		return -1
	}
	return strings.Compare(a, b)
}

func splitVersion(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '-' || r == '+' || r == '_' || r == ' ' })
}
