package builder

import (
	"github.com/Jpendy/brigade/internal/layered"
	tags "github.com/Jpendy/brigade/internal/tagged"
)

func build() { _, _ = layered.New(), tags.New() }
