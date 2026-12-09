// The page of web/index.html.
//
// Gocon is in two workers (worker.js), each with the same WebAssembly
// module.  One translates: it is sent the program whenever it changes,
// and answers with what is wrong with it and, if nothing is, with its
// ucode.  The other runs: it is sent ucode, and answers with what the
// program writes.  So a program is ready to run when Run is pressed,
// and one that runs does not keep the next from being translated.
//
// A program that runs cannot be interrupted, so Stop ends its worker
// and starts another.

"use strict";

const $ = (id) => document.getElementById(id);
const source = $("source"), gutter = $("gutter"), output = $("output");
const problems = $("problems"), count = $("count"), status = $("status");
const runButton = $("run"), stopButton = $("stop");

let module;                 // gocon, compiled
let checker, runner;        // the workers
let checkerReady = false, runnerReady = false;
let checking = false;       // a check is under way,
let sent = "";              // of this text;
let checked = null;         // the last answer: {text, ok, problems, u1, u2}
let wantRun = false;        // Run was pressed, and waits for a check or a worker
let running = false;
let failedAt = 0;           // the line of the run-time error that ended the last run

// ---- the workers

function startChecker() {
  checker = new Worker("worker.js");
  checker.onmessage = ({ data }) => {
    if (data.type === "ready") {
      checkerReady = true;
      if (library.size) checker.postMessage({ type: "library", files: [...library.values()] });
      check();
    } else if (data.type === "checked") {
      checking = false;
      if (data.need.length && source.value === sent) {
        // it links files that may be in the library: with them, it is checked again
        say("fetching what it links…");
        fetchLibrary(data.need).then((any) => {
          if (any) return check();
          checked = { text: sent, ...data };
          showProblems();
          wantRun = false;
          if (!running) say("not translated");
        });
        return;
      }
      checked = { text: sent, ...data };
      showProblems();
      if (source.value !== sent) check();
      else if (wantRun) run();
      else if (!running) say(checked.ok ? `translated in ${time(data.ms)}` : "not translated");
    }
  };
  checker.postMessage({ type: "init", module });
}

function startRunner() {
  runnerReady = false;
  runner = new Worker("worker.js");
  runner.onmessage = ({ data }) => {
    if (data.type === "ready") {
      runnerReady = true;
      if (library.size) runner.postMessage({ type: "library", files: [...library.values()] });
      runButton.disabled = false;
      if (wantRun) run();
    } else if (data.type === "out") {
      write(data.text);
    } else if (data.type === "done") {
      ended(data);
    } else if (data.type === "window") {
      showWindow(data);
    } else if (data.type === "pixels") {
      const w = windows.get(data.id);
      if (w) w.getContext("2d").putImageData(new ImageData(data.data, data.width, data.height), data.x, data.y);
    } else if (data.type === "unwindow") {
      const w = windows.get(data.id);
      if (w) w.parentNode.classList.add("closed");
      windows.delete(data.id);
    }
  };
  runner.postMessage({ type: "init", module });
}

// ---- the library
//
// The files that a program can link are in lib, translated, one to a
// name (lib/name.json), and lib/index.json says for each name what it
// links.  Only those that a program links are fetched, and those that
// they link, once; the workers are given them.

let libraryIndex;            // a promise of the index, or of {} if there is no library
const library = new Map();   // name -> {name, u1, u2}, of those fetched

// fetchLibrary fetches the files of these names and all that they
// link, and reports whether there were any that the workers now have
// and did not.
async function fetchLibrary(names) {
  libraryIndex ||= fetch("lib/index.json").then((r) => (r.ok ? r.json() : {})).catch(() => ({}));
  const index = await libraryIndex;
  const want = [];
  const add = (name) => {
    if (!Object.hasOwn(index, name) || library.has(name) || want.includes(name)) return;
    want.push(name);
    index[name].forEach(add);
  };
  names.forEach(add);
  if (want.length === 0) return false;
  let files;
  try {
    files = await Promise.all(want.map(async (name) => {
      const r = await fetch(`lib/${name}.json`);
      if (!r.ok) throw new Error(name);
      return { name, ...(await r.json()) };
    }));
  } catch {
    return false;
  }
  for (const f of files) library.set(f.name, f);
  if (checkerReady) checker.postMessage({ type: "library", files });
  if (runnerReady) runner.postMessage({ type: "library", files });
  return true;
}

// ---- translating

function check() {
  if (!checkerReady || checking) return;   // (the answer to the one under way asks again)
  checking = true;
  sent = source.value;
  checker.postMessage({ type: "check", id: 0, source: sent });
}

function showProblems() {
  problems.textContent = "";
  const list = checked.problems;
  const errors = list.filter((p) => !p.warning).length;
  count.textContent = list.length === 0 ? "" :
    [errors && plural(errors, "error"), list.length - errors && plural(list.length - errors, "warning")]
      .filter(Boolean).join(", ");
  if (list.length === 0) {
    const li = document.createElement("li");
    li.className = "none";
    li.textContent = "None.";
    problems.append(li);
  }
  for (const p of list) {
    const li = document.createElement("li");
    li.className = p.warning ? "warning" : "error";
    const where = document.createElement("span");
    where.className = "where";
    where.textContent = p.line ? `line ${p.line}` : "";
    const what = document.createElement("span");
    what.className = "what";
    what.textContent = p.message;
    li.append(where, what);
    if (p.line) {
      li.classList.add("at");
      li.title = "Go to the line";
      li.onclick = () => goTo(p.line);
    }
    problems.append(li);
  }
  showGutter();
}

const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;
const time = (ms) => (ms < 10 ? `${ms.toFixed(1)} ms` : ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(2)} s`);

// ---- running

function run() {
  if (running) return;
  wantRun = true;
  if (!checked || checked.text !== source.value) {
    say("translating…");
    check();   // its answer comes back here
    return;
  }
  if (!checked.ok) {
    wantRun = false;
    say("not translated: see Problems", true);
    return;
  }
  if (!runnerReady) {
    say("starting…");
    return;   // its "ready" comes back here
  }
  wantRun = false;
  running = true;
  failedAt = 0;
  showGutter();
  clearOutput();
  clearWindows();
  runButton.disabled = true;
  stopButton.disabled = false;
  say("running…");
  runner.postMessage({
    type: "run", u1: checked.u1, u2: checked.u2,
    args: $("args").value.split(/\s+/).filter(Boolean),
    input: $("input").value,
    trace: $("trace").checked ? -1 : 0,
  });
}

function ended(data) {
  running = false;
  stopButton.disabled = true;
  runButton.disabled = false;
  flush();
  if (data.error) {
    failedAt = data.line;
    showGutter();
    say(`${data.error}${data.line ? `, line ${data.line}` : ""}`, true);
  } else {
    say(`ended${data.status ? ` with status ${data.status}` : ""} in ${time(data.ms)}`, data.status !== 0);
  }
}

function stop() {
  if (!running) return;
  runner.terminate();
  running = false;
  stopButton.disabled = true;
  runButton.disabled = true;   // until the next worker is ready
  flush();
  note("stopped", true);
  say("stopped");
  startRunner();
}

// ---- the windows of a program that has graphics
//
// A window of Icon is a canvas here.  The worker sends its pixels, and
// is sent what the user does to it: the keys, as Icon has them, and the
// mouse (cmd/goconweb of the module graphics says how).

const windows = new Map();   // the canvases, by the number of the window
const frames = $("windows");

// Icon's numbers for the keys that have no character, which are X's.
const keys = {
  Home: 65360, ArrowLeft: 65361, ArrowUp: 65362, ArrowRight: 65363, ArrowDown: 65364,
  PageUp: 65365, PageDown: 65366, End: 65367, Insert: 65379,
  F1: 65470, F2: 65471, F3: 65472, F4: 65473, F5: 65474, F6: 65475,
  F7: 65476, F8: 65477, F9: 65478, F10: 65479, F11: 65480, F12: 65481,
};
const characters = { Enter: "\r", Backspace: "\b", Tab: "\t", Escape: "\x1b", Delete: "\x7f" };

function showWindow({ id, width, height, label }) {
  let canvas = windows.get(id);
  if (!canvas) {
    // A window that the program closed has stayed to be seen, until now:
    // one that opens windows again and again, as for dialog boxes, has
    // only the last of them, and those that are open.
    for (const old of [...frames.children]) if (old.classList.contains("closed")) old.remove();
    const frame = document.createElement("figure");
    const caption = document.createElement("figcaption");
    canvas = document.createElement("canvas");
    canvas.tabIndex = 0;
    frame.append(caption, canvas);
    frames.append(frame);
    windows.set(id, canvas);
    listen(id, canvas);
    canvas.focus();   // a new window has the keys, as on a desk
  }
  if (canvas.width !== width || canvas.height !== height) {
    canvas.width = width;
    canvas.height = height;
  }
  canvas.parentNode.children[0].textContent = label;
}

function listen(id, canvas) {
  let x = 0, y = 0, held = -1;
  const send = (what, e) => {
    if (!running || !windows.has(id)) return;
    runner.postMessage({ type: "event", id, what, x, y,
      control: !!e.ctrlKey, meta: !!(e.metaKey || e.altKey), shift: !!e.shiftKey });
  };
  const at = (e) => {
    // (the canvas may be shown smaller than it is)
    const box = canvas.getBoundingClientRect();
    x = Math.floor((e.clientX - box.left) * canvas.width / box.width);
    y = Math.floor((e.clientY - box.top) * canvas.height / box.height);
  };
  canvas.addEventListener("mousedown", (e) => {
    if (e.button > 2) return;
    at(e); held = e.button; canvas.focus(); send(-1 - e.button, e); e.preventDefault();
  });
  canvas.addEventListener("mouseup", (e) => {
    if (e.button > 2) return;
    at(e); held = -1; send(-4 - e.button, e);
  });
  canvas.addEventListener("mousemove", (e) => {
    at(e);
    if (held >= 0 && e.buttons) send(-7 - held, e);
  });
  canvas.addEventListener("contextmenu", (e) => e.preventDefault());
  canvas.addEventListener("keydown", (e) => {
    let what;
    if (e.key.length === 1) {
      what = e.key;
      // a letter with Control is a control character
      if (e.ctrlKey && /[a-z@\[\\\]^_]/i.test(what)) what = String.fromCharCode(what.toUpperCase().charCodeAt(0) & 31);
    } else if (e.key in characters) what = characters[e.key];
    else if (e.key in keys) what = keys[e.key];
    else return;
    send(what, e);
    e.preventDefault();
  });
}

function clearWindows() {
  windows.clear();
  frames.replaceChildren();
}

// ---- what the program writes
//
// It can write much faster than a page can show, so what arrives is
// kept and shown once for each frame, and only so much of it in all.

const most = 2_000_000;   // characters shown
let pending = "", shown = 0, scheduled = false;

function write(text) {
  pending += text;
  if (!scheduled) {
    scheduled = true;
    requestAnimationFrame(flush);
  }
}

function flush() {
  scheduled = false;
  if (pending === "") return;
  const room = most - shown;
  const text = pending.slice(0, Math.max(room, 0));
  const cut = pending.length > text.length && room > -1;
  pending = "";
  if (text === "" && !cut) return;
  const atEnd = output.scrollHeight - output.scrollTop - output.clientHeight < 40;
  output.append(text);
  shown += text.length;
  if (cut) {
    shown = most + 1;   // (so this is said once)
    note("the rest of what it writes is not shown", true);
  }
  if (atEnd) output.scrollTop = output.scrollHeight;
}

function note(text, bad) {
  const span = document.createElement("span");
  span.className = bad ? "note bad" : "note";
  span.textContent = `${output.textContent === "" || output.textContent.endsWith("\n") ? "" : "\n"}[${text}]\n`;
  output.append(span);
  output.scrollTop = output.scrollHeight;
}

function clearOutput() {
  output.textContent = "";
  pending = "";
  shown = 0;
}

function say(text, bad) {
  status.textContent = text;
  status.className = bad ? "bad" : "";
}

// ---- the program's text

function showGutter() {
  const lines = source.value.split("\n").length;
  const marked = new Map();
  for (const p of (checked && checked.text === source.value ? checked.problems : []))
    if (p.line && !p.warning) marked.set(p.line, p.message);
  if (failedAt) marked.set(failedAt, "the run-time error was here");
  const rows = [];
  for (let n = 1; n <= lines; n++) {
    const row = document.createElement("div");
    row.textContent = n;
    if (marked.has(n)) {
      row.className = "error";
      row.title = marked.get(n);
    }
    rows.push(row);
  }
  gutter.replaceChildren(...rows);
  gutter.scrollTop = source.scrollTop;
}

function goTo(line) {
  const lines = source.value.split("\n");
  if (line > lines.length) return;
  const start = lines.slice(0, line - 1).reduce((n, l) => n + l.length + 1, 0);
  source.focus();
  source.setSelectionRange(start, start + lines[line - 1].length);
  const height = parseFloat(getComputedStyle(source).lineHeight);
  source.scrollTop = Math.max(0, (line - 1) * height - source.clientHeight / 2);
}

function changed() {
  failedAt = 0;
  showGutter();
  save();
  check();
}

source.addEventListener("input", changed);
source.addEventListener("scroll", () => { gutter.scrollTop = source.scrollTop; });
source.addEventListener("keydown", (event) => {
  if (event.key === "Tab" && !event.shiftKey && !event.ctrlKey && !event.metaKey && !event.altKey) {
    event.preventDefault();   // three spaces, as Icon programs are indented
    source.setRangeText("   ", source.selectionStart, source.selectionEnd, "end");
    changed();
  }
});
document.addEventListener("keydown", (event) => {
  if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
    event.preventDefault();
    run();
  }
});
runButton.addEventListener("click", run);
stopButton.addEventListener("click", stop);
$("clear").addEventListener("click", clearOutput);

// ---- the examples, and what is kept from one visit to the next

const kept = ["args", "input"];

function save() {
  try {
    localStorage.setItem("gocon.source", source.value);
    for (const id of kept) localStorage.setItem(`gocon.${id}`, $(id).value);
  } catch {}   // (it may not be allowed)
}

function load(example) {
  source.value = example.source;
  $("args").value = example.args || "";
  $("input").value = example.input || "";
  if (example.input || example.args) $("given").open = true;
  source.scrollTop = 0;
  changed();
}

for (const [i, example] of examples.entries()) {
  const option = document.createElement("option");
  option.value = i;
  option.textContent = example.name;
  $("examples").append(option);
}
$("examples").addEventListener("change", (event) => {
  if (event.target.value !== "") load(examples[event.target.value]);
  event.target.value = "";
});
for (const id of kept) $(id).addEventListener("input", save);

let before = null;
try { before = localStorage.getItem("gocon.source"); } catch {}
if (before !== null && before.trim() !== "") {
  source.value = before;
  for (const id of kept) $(id).value = localStorage.getItem(`gocon.${id}`) || "";
} else {
  source.value = examples[1].source;
}
showGutter();

// ---- gocon itself

(async () => {
  try {
    if (location.protocol === "file:")
      throw new Error("this page must come from a server (see web/build), since a page that is a file cannot start a worker");
    const response = await fetch("gocon.wasm");
    if (!response.ok) throw new Error(`gocon.wasm: ${response.status} ${response.statusText} (web/build makes it)`);
    module = await WebAssembly.compile(await response.arrayBuffer());
    startChecker();
    startRunner();
  } catch (error) {
    say(`gocon could not be loaded: ${error.message}`, true);
  }
})();
