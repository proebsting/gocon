// The programs of the Example menu.  Each has a name, a program, and may
// have arguments and input.
const examples = [
  {
    name: "Hello",
    source: `procedure main()
   local i
   write("Hello, world.")
   every i := 1 to 3 do
      write("  ", i, " squared is ", i ^ 2)
end
`,
  },
  {
    name: "Generators",
    source: `# A procedure that suspends gives one result after another.
# "every" asks for all of them, and "\\" for only so many.

procedure main()
   every write(fib() \\ 12)
   write("primes below 60:")
   every writes(" ", primes(60))
   write()
end

procedure fib()
   local a, b
   a := b := 1
   repeat {
      suspend a
      a :=: b
      b +:= a
   }
end

procedure primes(limit)
   local n
   every n := 2 to limit do
      if not (n % (2 to n - 1) = 0) then suspend n
end
`,
  },
  {
    name: "Counting words",
    input: `It was the best of times, it was the worst of times,
it was the age of wisdom, it was the age of foolishness,
it was the epoch of belief, it was the epoch of incredulity.
`,
    source: `# String scanning takes the words from each line of the input, and a
# table counts them.  (Open "Arguments and input" to see the input.)

procedure main()
   local counts, line, pair
   counts := table(0)
   while line := read() do
      line ? while tab(upto(&letters)) do
         counts[map(tab(many(&letters)))] +:= 1
   every pair := !sort(counts) do      # [word, count], in order of the words
      write(right(pair[2], 4), "  ", pair[1])
end
`,
  },
  {
    name: "Eight queens",
    source: `# Backtracking: q(c) puts a queen in column c, in each row that is
# free, and is asked for another row when a later column has none.

global rows, up, down, solution

procedure main()
   local n
   n := 0
   rows := list(8, 0)
   up := list(15, 0)
   down := list(15, 0)
   solution := list(8)
   every q(1) & q(2) & q(3) & q(4) & q(5) & q(6) & q(7) & q(8) do {
      if (n +:= 1) <= 3 then show()
   }
   write(n, " solutions")
end

procedure q(c)
   local r
   every r := 1 to 8 do
      if rows[r] = up[8 + r - c] = down[r + c - 1] = 0 then {
         rows[r] := up[8 + r - c] := down[r + c - 1] := 1
         solution[c] := r
         suspend
         rows[r] := up[8 + r - c] := down[r + c - 1] := 0
      }
end

procedure show()
   local r, c
   every r := 1 to 8 do {
      every c := 1 to 8 do
         writes(if solution[c] = r then " Q" else " .")
      write()
   }
   write()
end
`,
  },
  {
    name: "Co-expressions",
    source: `# A co-expression is an expression that gives its results when it is
# asked, one at a time: here two of them are taken from in turn.

procedure main()
   local letters, numbers
   letters := create !"abcde"
   numbers := create seq(10, 10)
   while write(@letters, " ", @numbers)
   write("the letters gave ", *letters, " results")
end
`,
  },
  {
    name: "Graphics: a picture",
    source: `# A window is opened as a file is, with the mode "g".  The picture
# appears above the output.

procedure main()
   local i, n, x, y
   &window := open("a rose", "g", "size=400,400", "bg=black") | stop("no window")
   n := 7
   every i := 0 to 3600 do {
      Fg(PaletteColor("c1", "ABCDEFGHIJKLMNOPQRSTUVWX"[i / 150 + 1]))
      x := 200 + 180 * cos(n * i * &pi / 1800) * cos(i * &pi / 1800)
      y := 200 + 180 * cos(n * i * &pi / 1800) * sin(i * &pi / 1800)
      FillCircle(x, y, 2)
      }
   Fg("white")
   Font("sans,26")
   DrawString(10, 30, "r = cos 7t")
   write("drawn: ", WAttrib("size"), " pixels")
end
`,
  },
  {
    name: "Graphics: the mouse",
    source: `# Press and drag in the window to draw.  Click in it and type: the
# digits change the colour, "c" clears, and "q" ends the program.

procedure main()
   local e, x, y, colours
   &window := open("sketch", "g", "size=480,300") | stop("no window")
   colours := ["black", "red", "dark green", "blue", "orange", "purple"]
   WAttrib("linewidth=3")
   GotoRC(1, 1)
   writes(&window, " drag to draw; 1-6 colour, c clear, q quit")
   repeat case e := Event() of {
      &lpress:  { x := &x; y := &y; FillCircle(x, y, 1) }
      &ldrag:   { DrawLine(x, y, &x, &y); x := &x; y := &y }
      !"123456": { Fg(colours[e]); write("colour: ", Fg()) }
      "c":      EraseArea()
      "q":      break
      }
   write("done")
end
`,
  },
  {
    name: "Graphics: the library",
    source: `# The Icon program library is here to link: only what a program
# links is fetched.  This asks a question in a dialog box of the
# library, and draws the answer.  A dialog box is a window of its own,
# as it is in Icon: it comes below the picture.

link graphics

procedure main()
   local colour
   WOpen("size=360,200", "label=library") | stop("no window")
   repeat {
      case TextDialog("A colour?", , "dark green", 20, ["Draw", "Quit"]) of {
         "Quit": break
         "Draw": {
            colour := dialog_value[1]
            if Fg(colour) then {
               FillCircle(180, 100, 60)
               write("drew ", colour, ", which is ", ColorValue(colour))
               }
            else Notice(colour || " is not a colour.")
            }
         }
      }
   write("done")
end
`,
  },
  {
    name: "A run-time error",
    source: `# The message says where the program was, and how it got there.

procedure main()
   local shapes
   shapes := [[3, 4], [5, "twelve"], [8, 15]]
   every write(area(!shapes))
end

procedure area(sides)
   return sides[1] * sides[2] / 2
end
`,
  },
  {
    name: "A loop with no end",
    source: `# Stop ends it.

procedure main()
   local n
   every n := seq() do
      if n % 100000 = 0 then write(n)
end
`,
  },
];
