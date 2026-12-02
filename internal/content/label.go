package content

import "slices"

// Dimension is one of the fixed dimensions a Piece's Labels are given on. Its
// string is also the Label's key in pieces.json and its column in the store.
type Dimension string

const (
	Job          Dimension = "job"
	Topic        Dimension = "topic"
	Format       Dimension = "format"
	Look         Dimension = "look"
	Opening      Dimension = "opening"
	CallToAction Dimension = "call_to_action"
	CTADelivery  Dimension = "cta_delivery"
)

var Dimensions = []Dimension{Job, Topic, Format, Look, Opening, CallToAction, CTADelivery}

// AddedLater are the Dimensions a labels.yaml registered before them may
// leave out; any value given on one then stops the Batch.
var AddedLater = []Dimension{CTADelivery}

// Leading is the metrics that lead, in order, when a Post of a Piece with
// this Job is judged at a Batch read (decision #2). A leading number the
// store does not hold (3-second hold, For You share) is left out; checkout
// visits during the Batch's dates are a Batch-level number.
func Leading(job string) []Metric { return slices.Clone(leading[job]) }

var leading = map[string][]Metric{
	"growth": {"views", "follows_per_view"},
	"trust":  {"saves_per_view", "shares_per_view", "comments_per_view", "completion_percent"},
	"sales":  {"profile_visits_per_view", "comments_per_view"},
}

// MinLabelGroup is how many Posts a Label group needs before its median
// Multiple is given; a smaller group is MissingTooFew.
const MinLabelGroup = 4
