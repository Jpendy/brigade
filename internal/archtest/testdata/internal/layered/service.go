package layered

type Service struct{ Name string }

func New() *Service { return &Service{} }
