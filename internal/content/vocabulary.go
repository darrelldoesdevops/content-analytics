package content

import (
	"fmt"
	"slices"
)

// Unit is what a number or time is measured in, from the fixed list Units.
// Its name is unexported, so a Unit cannot be made from a free string; the
// zero Unit is no unit (plain text).
type Unit struct{ name string }

var (
	UnitCount             = Unit{"count"}
	UnitSeconds           = Unit{"seconds"}
	UnitHours             = Unit{"hours"}
	UnitDays              = Unit{"days"}
	UnitPercent           = Unit{"percent"}
	UnitTimes             = Unit{"times"}
	UnitViewsPerDay       = Unit{"views per day"}
	UnitUTC               = Unit{"UTC, RFC 3339"}
	UnitUTCFractions      = Unit{"UTC, RFC 3339 with fractions"}
	UnitPacificDay        = Unit{"YYYY-MM-DD, Pacific"}
	UnitJSONArray         = Unit{"JSON array"}
	UnitJSONDays          = Unit{"JSON array of YYYY-MM-DD"}
	UnitOfMetric          = Unit{"metrics.unit"}
	UnitOfMetricOrPerView = Unit{"metrics.unit, or percent for a per-view rate"}
	UnitOfValue           = Unit{"same as value"}
	UnitOfRow             = Unit{"unit"}
)

var units = []Unit{UnitCount, UnitSeconds, UnitHours, UnitDays, UnitPercent, UnitTimes, UnitViewsPerDay, UnitUTC, UnitUTCFractions, UnitPacificDay, UnitJSONArray, UnitJSONDays, UnitOfMetric, UnitOfMetricOrPerView, UnitOfValue, UnitOfRow}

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
// unexported, so a reason cannot be made from a free string; the zero
// MissingReason means nothing is missing.
type MissingReason struct{ text string }

var (
	MissingNotYetRead    = MissingReason{"not yet read"}
	MissingPastLimit     = MissingReason{string(PastLimit)}
	MissingNoBaseline    = MissingReason{"no baseline yet"}
	MissingNoPublishTime = MissingReason{"no publish time"}
	MissingNoViews       = MissingReason{"views is 0"}
	MissingNotRegistered = MissingReason{"not registered"}
	MissingTypeUnknown   = MissingReason{"type unknown"}
)

var missingReasons = []MissingReason{MissingNotYetRead, MissingPastLimit, MissingNoBaseline, MissingNoPublishTime, MissingNoViews, MissingNotRegistered, MissingTypeUnknown}

// MissingReasons is every fixed MissingReason there is.
func MissingReasons() []MissingReason { return slices.Clone(missingReasons) }

// RefusedBy is a checkout day's MissingReason when Vercel refused to answer
// for it, in Vercel's own words.
func RefusedBy(sourceWords string) MissingReason { return MissingReason{sourceWords} }

func (r MissingReason) String() string { return r.text }

func (r MissingReason) MarshalText() ([]byte, error) { return []byte(r.text), nil }
