package params

func Separate(first string, second string) (count int, err error) { return 0, nil }

func Params(first, second string) {}

func Results() (count, total int) { return 0, 0 }

func TypeParams[Key, Value comparable](key Key, value Value) {}

func Literal() func(int, int) {
	return func(first, second int) {}
}

type Doer interface {
	Do(first, second int)
}
