package tagged

type thing struct {
	ID int64 `json:"id"`
}

type Service struct{}

func New() *Service { return &Service{} }
