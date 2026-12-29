package advisor

import "time"

// brasilia is the clock of B3. Brazil keeps no summer time since 2019.
var brasilia = time.FixedZone("BRT", -3*3600)
