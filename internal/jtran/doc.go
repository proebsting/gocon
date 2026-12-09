// Package jtran is jtran, the translator of Jcon, which is an Icon
// program, as gocon translates it to Go.  It is gocon's front end: it
// reads an Icon source file and writes its decorated syntax tree, or
// its ucode.  It is not the whole of jtran: what makes Jcon's
// intermediate code, and of that the bytecode of the Java virtual
// machine, is left out (regen lists what is taken).
//
// jtran.go is generated, by regen in this directory, from the sources in
// Jcon's tran directory, and is not to be edited.  Those sources are
// under the licence in COPYRIGHT.
//
// jtran.u1 and jtran.u2 are the same program as ucode, the code of
// Icon's virtual machine, which regen also makes.  goconx runs them
// ("goconx jtran.u1 ..."), and nothing else here uses them: they are a
// second way to have the translator when jtran.go is to be made again.
//
// Main runs the program, as the main of an Icon program does.  Package
// front runs it inside the process that wants a file translated
// (rt.Embed), or, if it is told to, as a process of its own.
package jtran
