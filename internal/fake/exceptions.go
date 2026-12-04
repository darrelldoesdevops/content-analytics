package fake

type exception struct {
	reason, expires, approved string
}

var undocumentedSent = map[string]exception{
	"environment": {
		reason:  "neither Vercel page lists it; the checkout collector sends environment=production since #66, and both pages say they count production by default. A documented way is environment eq 'production' in filter",
		expires: "2027-01-31",
	},
}
