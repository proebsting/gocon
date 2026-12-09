// Extest-helper is the extension extest as a helper.
package main

import (
	"gocon/ext"
	"gocon/ext/extest"
)

func main() { ext.Serve(extest.Package()) }
