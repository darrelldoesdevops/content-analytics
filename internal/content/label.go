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
)

var Dimensions = []Dimension{Job, Topic, Format, Look, Opening, CallToAction}
