package content

import (
	"fmt"
	"slices"
)

// Unit is what a number or time is measured in, from the fixed list Units.
// Its name is unexported and only listUnit makes one, adding it to the list, so a
// Unit cannot be made from a free string; the zero Unit is no unit (plain text).
type Unit struct{ name string }

var units []Unit

var (
	UnitCount             = listUnit("count")
	UnitSeconds           = listUnit("seconds")
	UnitHours             = listUnit("hours")
	UnitDays              = listUnit("days")
	UnitPercent           = listUnit("percent")
	UnitTimes             = listUnit("times")
	UnitViewsPerDay       = listUnit("views per day")
	UnitUTC               = listUnit("UTC, RFC 3339")
	UnitUTCFractions      = listUnit("UTC, RFC 3339 with fractions")
	UnitPacificDay        = listUnit("YYYY-MM-DD, Pacific")
	UnitJSONArray         = listUnit("JSON array")
	UnitJSONObject        = listUnit("JSON object")
	UnitJSONDays          = listUnit("JSON array of YYYY-MM-DD")
	UnitProportion        = listUnit("proportion")
	UnitOfMetric          = listUnit("metrics.unit")
	UnitOfMetricOrPerView = listUnit("metrics.unit, or percent for a per-view rate")
	UnitOfValue           = listUnit("same as value")
	UnitOfRow             = listUnit("unit")
)

func listUnit(name string) Unit {
	u := Unit{name}
	units = append(units, u)
	return u
}

// Units is every Unit there is.
func Units() []Unit { return slices.Clone(units) }

// ParseUnit is the Unit named s, refusing a name not on the list.
func ParseUnit(s string) (Unit, error) {
	for _, u := range units {
		if u.name == s {
			return u, nil
		}
	}
	return Unit{}, fmt.Errorf("unknown unit %q: add it to content.Units and GLOSSARY.md first", s)
}

func (u Unit) String() string { return u.name }

func (u Unit) MarshalText() ([]byte, error) { return []byte(u.name), nil }

// MissingReason says why a number is missing, from the fixed list
// MissingReasons, or in a source's own words through RefusedBy. Its text is
// unexported and only listReason makes one, adding it to the list, so a reason
// cannot be made from a free string; the zero MissingReason means nothing is
// missing.
type MissingReason struct{ text string }

var missingReasons []MissingReason

var (
	MissingNotYetRead    = listReason("not yet read")
	MissingPastLimit     = listReason(string(PastLimit))
	MissingNoBaseline    = listReason("no baseline yet")
	MissingNoPublishTime = listReason("no publish time")
	MissingNoViews       = listReason("views is 0")
	MissingNotRegistered = listReason("not registered")
	MissingTypeUnknown   = listReason("type unknown")
	MissingNeverRead     = listReason("never read")
	MissingTooFew        = listReason("too few")
)

func listReason(text string) MissingReason {
	r := MissingReason{text}
	missingReasons = append(missingReasons, r)
	return r
}

// MissingReasons is every fixed MissingReason there is.
func MissingReasons() []MissingReason { return slices.Clone(missingReasons) }

// RefusedBy is a checkout day's MissingReason when Vercel refused to answer
// for it, in Vercel's own words.
func RefusedBy(sourceWords string) MissingReason { return MissingReason{sourceWords} }

func (r MissingReason) String() string { return r.text }

func (r MissingReason) MarshalText() ([]byte, error) { return []byte(r.text), nil }
