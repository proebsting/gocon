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
// Main runs the program with the arguments of the process, as an Icon
// program is run, so package front runs it as a process of its own.
package jtran
