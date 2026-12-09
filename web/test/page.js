// web/test/page.js -- tries the page without a browser
//
//	web/build && node web/test/page.js
//
// It runs web/page.js against a small imitation of a page, with real
// workers that have web/gocon.wasm in them (node's threads, made to look
// like a page's workers by web/test/worker.js), and does what a visitor
// would: types, runs, stops.  It says what it saw, and ends with a
// status that is not 0 if that is not what was expected.  It is no test
// of how the page looks.
const fs = require("fs"), path = require("path"), vm = require("vm");
const { Worker: Thread } = require("worker_threads");
const dir = path.join(__dirname, "..");
let failed = 0;
const expect = (what, ok) => { if (!ok) { failed++; console.log("NOT AS EXPECTED:", what); } };

class El {
  constructor(tag) { this.tag = tag; this.children = []; this.handlers = {}; this._text = ""; this.value = ""; this.className = "";
    this.classList = { add: (c) => { this.className += " " + c; }, contains: (c) => this.className.split(" ").includes(c) }; this.scrollTop = 0; this.scrollHeight = 0; this.clientHeight = 0; this.disabled = false; this.checked = false; }
  addEventListener(t, f) { (this.handlers[t] ||= []).push(f); }
  fire(t, e = {}) { for (const f of this.handlers[t] || []) f({ target: this, preventDefault() {}, ...e }); }
  append(...xs) { for (const x of xs) { this.children.push(x); if (x instanceof El) x.parentNode = this; } }
  replaceChildren(...xs) { this.children = xs; }
  remove() { this.parentNode.children = this.parentNode.children.filter((c) => c !== this); }
  // a canvas: what is put in it is kept, a pixel at a time
  getContext() { return { putImageData: (img, x, y) => { this.puts = (this.puts || 0) + 1; this.pixels ||= new Map();
    for (let j = 0; j < img.height; j++) for (let i = 0; i < img.width; i++) this.pixels.set(`${x + i},${y + j}`, Array.from(img.data.slice(4 * (j * img.width + i), 4 * (j * img.width + i) + 3)).join(",")); } }; }
  getBoundingClientRect() { return { left: 0, top: 0, width: this.width, height: this.height }; }
  get textContent() { return this._text + this.children.map((c) => (typeof c === "string" ? c : c.textContent)).join(""); }
  set textContent(t) { this._text = String(t); this.children = []; }
  focus() {} setSelectionRange(a, b) { this.selection = [a, b]; } setRangeText() {}
  click() { if (this.onclick) this.onclick(); this.fire("click"); }
}
const els = {};
const document = { getElementById: (id) => (els[id] ||= new El(id)), createElement: (t) => new El(t), addEventListener() {} };
const store = {};
const fetched = [];   // what the page has fetched
const sandbox = {
  document, console, setTimeout, Math, parseFloat, Map, Promise, Error, WebAssembly, String,
  ImageData: class { constructor(data, width, height) { Object.assign(this, { data, width, height }); } },
  localStorage: { getItem: (k) => (k in store ? store[k] : null), setItem: (k, v) => { store[k] = v; } },
  location: { protocol: "http:" },
  getComputedStyle: () => ({ lineHeight: "20px" }),
  requestAnimationFrame: (f) => setTimeout(f, 16),
  fetch: async (f) => {
    fetched.push(f);
    const ok = fs.existsSync(path.join(dir, f));
    return { ok, arrayBuffer: async () => fs.readFileSync(path.join(dir, f)), json: async () => JSON.parse(fs.readFileSync(path.join(dir, f), "utf8")) };
  },
  Object,
  Worker: class {
    constructor(file) { this.t = new Thread(path.join(__dirname, "worker.js"), { workerData: { dir } }); this.t.on("message", (data) => this.onmessage({ data })); this.t.on("error", (e) => console.log("WORKER ERROR", e)); }
    postMessage(m) { this.t.postMessage(m); }
    terminate() { this.t.terminate(); }
  },
};
vm.createContext(sandbox);
vm.runInContext(fs.readFileSync(path.join(dir, "examples.js"), "utf8") + "\n" + fs.readFileSync(path.join(dir, "page.js"), "utf8"), sandbox);

const $ = (id) => els[id];
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const until = async (what, f, ms = 20000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error("waited too long for " + what + "; status: " + $("status").textContent); await sleep(10); } };
const type = (text) => { $("source").value = text; $("source").fire("input"); };
const example = (name) => { const i = vm.runInContext("examples", sandbox).findIndex((e) => e.name === name); $("examples").value = String(i); $("examples").fire("change"); };
const show = (label) => console.log(`${label}: status=${JSON.stringify($("status").textContent)} problems=${JSON.stringify($("problems").textContent)} count=${JSON.stringify($("count").textContent)}`);

(async () => {
  await until("ready", () => !$("run").disabled);
  await until("first check", () => /translated/.test($("status").textContent));
  show("start (the Generators example)");
  console.log("gutter lines:", $("gutter").children.length);

  $("status").textContent = ""; $("run").click();
  await until("run", () => /ended/.test($("status").textContent));
  console.log("output:", JSON.stringify($("output").textContent.slice(0, 60)), "…");
  expect("the example's output", $("output").textContent.startsWith("1\n1\n2\n3\n5\n"));

  // Run pressed at once after typing: it waits for the check
  type('procedure main(a)\n   write("typed ", a[1], " ", read())\nend\n');
  $("args").value = "arg1 arg2"; $("input").value = "an input line\n";
  $("status").textContent = ""; $("run").click();
  await until("typed run", () => /ended/.test($("status").textContent));
  console.log("typed, then run:", JSON.stringify($("output").textContent));
  expect("arguments and input", $("output").textContent === "typed arg1 an input line\n");

  type("procedure main()\n   write(1 +)\nend\n");
  await until("error", () => /not translated/.test($("status").textContent));
  show("a syntax error");
  expect("the problem and its line", $("problems").textContent.includes("invalid argument") && $("gutter").children[1].className === "error");
  console.log("gutter marks:", $("gutter").children.map((c, i) => (c.className ? i + 1 : "")).filter(Boolean), "title:", $("gutter").children[1].title);
  $("status").textContent = ""; $("run").click(); await sleep(100); show("run refused");
  $("problems").children[0].onclick(); console.log("selection after click:", $("source").selection);
  expect("the line selected", $("source").selection[0] === 17);

  example("A run-time error"); $("status").textContent = ""; $("run").click();
  await until("error run", () => /Run-time error/.test($("status").textContent));
  show("a run-time error");
  expect("the line of the error marked", $("gutter").children[9].className === "error");
  console.log("gutter marks:", $("gutter").children.map((c, i) => (c.className ? i + 1 : "")).filter(Boolean));

  example("A loop with no end"); $("status").textContent = ""; $("run").click();
  await until("loop output", () => /300000/.test($("output").textContent));
  console.log("loop running; stop disabled:", $("stop").disabled, "run disabled:", $("run").disabled);
  // while it runs, the program can still be edited and checked
  type("procedure main()\n   every write(1 to 3\nend\n");
  await until("check while running", () => $("problems").textContent !== "None.");
  show("edited while the loop runs");
  expect("a check while a program runs", $("count").textContent === "1 error");
  $("stop").click();
  console.log("after stop:", JSON.stringify($("output").textContent.slice(-12)), "status:", $("status").textContent);
  example("Hello"); $("status").textContent = ""; $("run").click();
  await until("run after stop", () => /ended/.test($("status").textContent));
  console.log("after stop, Hello:", JSON.stringify($("output").textContent));
  expect("a run after a stop", $("output").textContent === "Hello, world.\n  1 squared is 1\n  2 squared is 4\n  3 squared is 9\n");

  // much output
  type('procedure main()\n   every write(1 to 400000, " ", repl("x", 20))\nend\n'); $("status").textContent = ""; $("run").click();
  await until("big", () => /ended/.test($("status").textContent), 60000);
  await sleep(50);
  console.log("big output shown:", $("output").textContent.length, "chars; tail:", JSON.stringify($("output").textContent.slice(-50)), $("status").textContent);
  expect("output cut off", $("output").textContent.endsWith("[the rest of what it writes is not shown]\n"));

  // graphics: a picture, which is drawn in a canvas of the page
  example("Graphics: a picture"); $("status").textContent = ""; $("run").click();
  await until("picture", () => /ended/.test($("status").textContent), 60000);
  let canvas = $("windows").children[0].children[1];
  console.log("picture:", $("windows").children[0].children[0].textContent, canvas.width, canvas.height, "puts:", canvas.puts,
    "corner:", canvas.pixels.get("399,399"), "text:", canvas.pixels.get("11,13"), JSON.stringify($("output").textContent));
  expect("a picture", canvas.width === 400 && canvas.pixels.get("399,399") === "0,0,0" && canvas.pixels.size === 160000 &&
    $("output").textContent === "drawn: 400,400 pixels\n");
  expect("something drawn", new Set(canvas.pixels.values()).size > 10);

  // graphics: the mouse and the keys go to the program
  example("Graphics: the mouse"); $("status").textContent = ""; $("run").click();
  await until("sketch window", () => $("windows").children.length === 1 && $("windows").children[0].children[0].textContent === "sketch" && $("windows").children[0].children[1].puts > 1);
  canvas = $("windows").children[0].children[1];
  const mouse = (t, x, y, more = {}) => canvas.fire(t, { clientX: x, clientY: y, button: 0, buttons: 1, ...more });
  const key = (k, more = {}) => canvas.fire("keydown", { key: k, ...more });
  key("2");
  await until("colour", () => /colour: red/.test($("output").textContent));
  mouse("mousedown", 100, 100); mouse("mousemove", 200, 100); mouse("mouseup", 200, 100);
  await until("line drawn", () => canvas.pixels.get("150,100") === "255,0,0");
  console.log("sketch: on the line:", canvas.pixels.get("150,100"), "off it:", canvas.pixels.get("150,120"));
  expect("a line where the mouse went", canvas.pixels.get("150,120") === "255,255,255");
  key("q");
  await until("sketch ended", () => /ended/.test($("status").textContent));
  expect("the program saw the keys", $("output").textContent === "colour: red\ndone\n");

  // a file that is nowhere to link
  type("link nosuchfile\nprocedure main()\nend\n");
  await until("no such file", () => /no such file/.test($("problems").textContent));
  show("link of nothing");

  // the library: what a program links is fetched, and only that
  if (fs.existsSync(path.join(dir, "lib/index.json"))) {
    fetched.length = 0;
    type("link options\nprocedure main(args)\n   write(image(options([\"-n\", \"3\"], \"n+\")[\"n\"]))\nend\n");
    $("status").textContent = ""; $("run").click();
    await until("options", () => /ended/.test($("status").textContent), 60000);
    console.log("linked options:", JSON.stringify($("output").textContent), "fetched:", fetched.join(" "));
    expect("a procedure of the library", $("output").textContent === "3\n");
    expect("only what it links", fetched.join() === "lib/options.json");

    example("Graphics: the library"); $("status").textContent = ""; $("run").click();
    // a dialog box of the library is a second window, which has the keys
    const dialog = () => $("windows").children.filter((f) => !f.classList.contains("closed"))[1];
    await until("dialog", () => dialog() && dialog().children[1].puts > 3, 60000);
    await sleep(300);
    console.log("library example fetched", fetched.length - 1, "files; windows:", $("windows").children.length);
    dialog().children[1].fire("keydown", { key: "Enter" });
    await until("drawn", () => /drew dark green, which is 0,/.test($("output").textContent), 20000);
    const before = fetched.length;
    await until("dialog again", () => dialog() && dialog().children[1].puts > 3, 20000);
    await sleep(300);
    dialog().children[1].fire("keydown", { key: "Enter" });
    await until("drawn twice", () => $("output").textContent.split("drew").length === 3, 20000);
    console.log("windows in the page:", $("windows").children.length, JSON.stringify($("output").textContent));
    expect("nothing fetched twice", fetched.length === before && new Set(fetched).size === fetched.length);
    expect("old dialogs are gone", $("windows").children.length <= 3);
    $("stop").click();
  } else console.log("(there is no library in web/lib: not tried)");
  console.log("kept:", Object.keys(store));
  process.exit(failed ? 1 : 0);
})().catch((e) => { console.log("FAILED:", e.message); process.exit(1); });
