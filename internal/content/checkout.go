package content

import "time"

// CheckoutFrom is the Pacific midnight checkout visits are counted from.
var CheckoutFrom = time.Date(2026, 11, 23, 0, 0, 0, 0, Pacific)

// CheckoutGoal is the visitors on the checkout page that the count since
// CheckoutFrom is measured against.
const CheckoutGoal = 1000
