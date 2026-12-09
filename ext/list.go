package ext

// A List is a list that an extension and the program share: the one
// exception to the rule that what passes between them is a copy.  The
// program has it as a list like any other, which it may read and
// change; the extension reads it with Get and changes it with Set.
//
// It is for what Icon itself gives a program as a list that is live,
// as it does the events that are pending for a window.
//
// Get and Set are to be called only while a function, keyword or
// method of the extension is being called: the program is then
// waiting, and the list is not changing under it.  What happens in an
// extension at another time is kept there until the next call.
type List struct {
	values []Value // while the program has not been given the list
	get    func() []Value
	set    func([]Value)
}

// NewList returns a new shared list, with the values.
func NewList(values ...Value) *List { return &List{values: values} }

// Get returns the values of the list, as they are now: a copy.
func (l *List) Get() []Value {
	if l.get != nil {
		return l.get()
	}
	return append([]Value(nil), l.values...)
}

// Set makes the values the values of the list.
func (l *List) Set(values []Value) {
	if l.set != nil {
		l.set(values)
		return
	}
	l.values = append([]Value(nil), values...)
}

// Bind is for the run-time system, and for a connection: it returns
// the values of the list, which whoever calls it has from then on, and
// Get and Set are thereafter get and set.
func (l *List) Bind(get func() []Value, set func([]Value)) []Value {
	values := l.values
	l.values, l.get, l.set = nil, get, set
	return values
}
