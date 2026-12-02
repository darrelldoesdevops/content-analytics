package content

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
