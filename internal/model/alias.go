package model

import (
	"fmt"
	"strings"
)

// AliasMap resolves raw supplier names (as they appear in supplier files) to
// canonical names so that a single supplier referenced under several names is
// counted once. The map is built from the supplier_aliases configuration that
// maps a canonical name to its accepted aliases.
type AliasMap struct {
	toCanonical map[string]string
}

// NewAliasMap builds an AliasMap from a canonical->aliases mapping. It returns
// an error if a name is declared as an alias under more than one canonical
// supplier, which would make resolution ambiguous.
func NewAliasMap(aliases map[string][]string) (*AliasMap, error) {
	m := &AliasMap{toCanonical: make(map[string]string)}
	for canonical, list := range aliases {
		canonical = strings.TrimSpace(canonical)
		if canonical == "" {
			continue
		}
		if _, dup := m.toCanonical[canonical]; dup {
			return nil, fmt.Errorf("canonical supplier %q declared more than once", canonical)
		}
		m.toCanonical[canonical] = canonical
		for _, a := range list {
			a = strings.TrimSpace(a)
			if a == "" || a == canonical {
				continue
			}
			if _, exists := m.toCanonical[a]; exists {
				return nil, fmt.Errorf("alias %q is declared under more than one canonical supplier", a)
			}
			m.toCanonical[a] = canonical
		}
	}
	return m, nil
}

// Resolve returns the canonical name for raw. Unknown names resolve to
// themselves.
func (a *AliasMap) Resolve(raw string) string {
	if a == nil {
		return raw
	}
	if c, ok := a.toCanonical[raw]; ok {
		return c
	}
	return raw
}

// IsRegistered reports whether raw is a known canonical or alias name.
func (a *AliasMap) IsRegistered(raw string) bool {
	if a == nil {
		return false
	}
	_, ok := a.toCanonical[raw]
	return ok
}

// NormalizeName collapses case and surrounding/internal whitespace so that
// names differing only by capitalization or spacing compare equal. It is used
// to detect supplier name variants that should be reconciled by aliases.
func NormalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}
