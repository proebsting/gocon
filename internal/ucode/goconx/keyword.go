package goconx

import "gocon/rt"

// keyword pushes the value of &name, or the variable if it is one.  The
// keywords that are always the same value are not here: see
// constKeywords.
func (m *machine) keyword(name string) {
	switch name {
	case "pos":
		m.push(rt.PosVar)
	case "subject":
		m.push(rt.SubjectVar)
	case "random":
		m.push(rt.RandomVar)
	case "trace":
		m.push(rt.TraceVar)
	case "error":
		m.push(rt.ErrorsVar)
	case "dump":
		m.push(rt.DumpVar)
	case "progname":
		m.push(rt.PrognameVar)
	case "current":
		m.push(rt.Current())
	case "source":
		m.push(rt.Source())
	case "level":
		m.push(rt.Int(rt.Level))
	case "line":
		m.push(rt.Int(m.line))
	case "file":
		m.push(rt.Str(m.file))
	case "time":
		m.push(rt.Time())
	case "date":
		m.push(rt.Date())
	case "clock":
		m.push(rt.Clock())
	case "dateline":
		m.push(rt.Dateline())
	case "host":
		m.push(rt.Host())
	case "features":
		m.generate(rt.Features(), 0)
	case "collections":
		m.generate(rt.Collections(), 0)
	case "regions":
		m.generate(rt.Regions(), 0)
	case "storage":
		m.generate(rt.Storage(), 0)
	case "allocated":
		m.generate(rt.Allocated(), 0)
	case "errornumber":
		m.generate(rt.ErrorNumber(), 0)
	case "errortext":
		m.generate(rt.ErrorText(), 0)
	case "errorvalue":
		m.generate(rt.ErrorValue(), 0)
	case "window", "interval", "x", "y", "row", "col", "control", "meta", "shift":
		m.fail() // (for want of a window)
	default:
		rt.Runerr(rt.Int(500), rt.Str("&"+name))
	}
}

// extKeyword is keyword for a keyword that an extension has.
func (m *machine) extKeyword(name string) {
	if v, ok, _ := rt.Keyword(name); ok {
		m.push(v)
	} else {
		m.fail()
	}
}
