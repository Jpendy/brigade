package noregister

type Service struct{}

func New() *Service { return &Service{} }
