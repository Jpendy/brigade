package tagged

type Service struct {
	Name string `json:"name"`
}

func New() *Service { return &Service{} }
