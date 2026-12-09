// a Web Worker's globals, for worker.js under node's worker_threads
const { parentPort, workerData } = require("worker_threads");
const path = require("path");
globalThis.importScripts = (f) => require(path.join(workerData.dir, f));
globalThis.postMessage = (m) => parentPort.postMessage(m);
parentPort.on("message", (data) => globalThis.onmessage({ data }));
require(path.join(workerData.dir, "worker.js"));
// (worker.js assigns to onmessage as a global)
