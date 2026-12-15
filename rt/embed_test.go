package rt

import "testing"

// A translated program says as it begins that the run-time system is to
// trace its co-expressions, and perhaps that &dump is to be honoured.
// When it ran embedded, as the translator does, that must not last: the
// program that comes next may be an interpreter's, which writes its own
// trace messages, and each would then be there twice.
func TestEmbeddedFlags(t *testing.T) {
	for _, before := range []bool{false, true} {
		Traces, Dumps = before, before
		status, _ := Embed(func() {
			Traces, Dumps = !before, !before
			Run(func() {})
		}, nil, nil)
		if status != 0 {
			t.Errorf("status %d", status)
		}
		if Traces != before || Dumps != before {
			t.Errorf("Traces, Dumps were %v, and are %v, %v after an embedded program", before, Traces, Dumps)
		}
	}
	Traces, Dumps = false, false
}
