package spreadsheet

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

type matching struct {
	byKey   map[string]customer.Named
	created []string
	matched int
	similar [][]string
}

func matchCustomers(existing []customer.Named, listed []string, documents []invoice.Imported) matching {
	stored := make(map[string]customer.Named, len(existing))
	for _, known := range existing {
		if _, taken := stored[normalized(known.Name)]; !taken {
			stored[normalized(known.Name)] = known
		}
	}
	names := slices.Clone(listed)
	for _, document := range documents {
		names = append(names, document.CustomerName)
	}
	found := matching{byKey: map[string]customer.Named{}}
	for _, name := range names {
		key := normalized(name)
		if _, seen := found.byKey[key]; seen {
			continue
		}
		known, ok := stored[key]
		if ok {
			found.matched++
		} else {
			known = customer.Named{Name: name}
			found.created = append(found.created, name)
		}
		found.byKey[key] = known
	}
	found.similar = similarNames(found.byKey, existing)
	return found
}

func similarNames(used map[string]customer.Named, existing []customer.Named) [][]string {
	all := make(map[string]string, len(used)+len(existing))
	for _, known := range existing {
		all[normalized(known.Name)] = known.Name
	}
	for key, known := range used {
		all[key] = known.Name
	}
	groups := map[string][]string{}
	fromFile := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(all)) {
		alike := likeness(all[key])
		if alike == "" {
			continue
		}
		groups[alike] = append(groups[alike], all[key])
		if _, ok := used[key]; ok {
			fromFile[alike] = true
		}
	}
	var similar [][]string
	for _, alike := range slices.Sorted(maps.Keys(groups)) {
		if fromFile[alike] && len(groups[alike]) > 1 {
			similar = append(similar, groups[alike])
		}
	}
	return similar
}

func likeness(name string) string {
	words := strings.FieldsFunc(strings.ReplaceAll(strings.ToLower(name), ".", ""), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var joined []string
	initials := ""
	for _, word := range words {
		if len(word) == 1 {
			initials += word
			continue
		}
		joined = append(joined, initials, word)
		initials = ""
	}
	joined = append(joined, initials)
	return strings.Join(slices.DeleteFunc(joined, func(word string) bool {
		switch word {
		case "srl", "srls", "snc", "sas", "spa":
			return true
		}
		return false
	}), "")
}
