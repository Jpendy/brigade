package builderhttp

import "github.com/Jpendy/brigade/internal/layered"

// Register builds another domain's service instead of receiving it: flagged.
func Register() { _ = layered.New() }
