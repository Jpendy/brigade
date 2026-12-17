// Package nolint holds suppressions for TestSuppressionProblemsFlagsFixture: lines 6 to 10 each switch off a
// repo-wide ban; line 11 names another linter, which is allowed.
package nolint

var (
	a = 1 //nolint:depguard // fixture
	b = 2 //nolint:gochecknoglobals // fixture
	c = 3 //nolint:gosec,forbidigo // fixture
	d = 4 //nolint:all // fixture
	f = 6 //nolint:sloglint // fixture
	e = 5 //nolint:gosec // fixture
)
