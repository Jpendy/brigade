package builder

import (
	"github.com/Jpendy/brigade/internal/layered"
	tags "github.com/Jpendy/brigade/internal/tagged"
)

type Service struct{}

func New() *Service {
	layered.New()
	tags.New()
	return &Service{}
}
