// The worker that has gocon in it (cmd/goconweb, as WebAssembly).  The
// page sends it the compiled module first, and then the requests that
// cmd/goconweb describes, which go on to Go as they are.
importScripts("wasm_exec.js");

onmessage = async (event) => {
  if (event.data.type === "init") {
    const go = new Go();
    const instance = await WebAssembly.instantiate(event.data.module, go.importObject);
    go.run(instance); // it says {type: "ready"} when goconRequest is there
  } else {
    goconRequest(event.data);
  }
};
