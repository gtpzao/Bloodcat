/* Bloodcat browser host adapter. Blood WASM owns validation and protocol
 * transitions; this file only bridges browser promises and transport calls. */
export function createBloodcatBrowserHost(core, transport) {
  const expect = (mode, state, event, wanted) => {
    const next = core.bc_web_step(mode, state, event);
    if (next !== wanted) throw new Error("invalid Bloodcat operation state");
    return next;
  };
  const text = x => typeof x === "string" ? x : "";
  const isObject = x => x !== null && typeof x === "object";
  const now = () => transport.now ? transport.now() : performance.now();
  const errorFor = (mode, code) => new Error(
    code === 1 ? (mode === 1 ? "tailcatListen requires an options object" : "tailcatDial requires an options object")
    : code === 2 ? "onConnection function is required"
    : code === 3 ? "derpMapURL is required"
    : "addr is required"
  );
  function connection(raw, port, onClose) {
    let closed = false;
    return {
      port,
      async read() {
        if (closed) return null;
        const result = await transport.read(raw, 65536);
        const count = result.bytes?.byteLength || 0;
        const kind = core.bc_web_read_kind(BigInt(count), result.status || 0);
        if (kind === 1) return result.bytes;
        if (kind === 0) return null;
        throw result.error || new Error("read failed");
      },
      async write(...args) {
        if (core.bc_web_write_validate(args.length) || !(args[0] instanceof Uint8Array))
          throw new Error("write requires a Uint8Array");
        return transport.write(raw, args[0]);
      },
      async closeWrite() { return transport.closeWrite(raw); },
      close() {
        if (closed) return;
        closed = true;
        transport.closeConnection(raw);
        if (onClose) onClose();
      }
    };
  }
  async function tailcatListen(...args) {
    const o = args[0];
    const code = core.bc_web_listen_validate(args.length, isObject(o)?1:0,
      typeof o?.onConnection === "function"?1:0, text(o?.derpMapURL).length);
    if (code) throw errorFor(1, code);
    let state = expect(1,0,1,10), server;
    try {
      const saved = text(o.privateKey);
      const key = saved ? await transport.parsePrivateKey(saved) : await transport.newPrivateKey();
      const flags = core.bc_web_key_policy(saved?1:0, key.pskZero?1:0);
      if (flags & 2) await transport.ensurePresharedKey(key);
      state = expect(1,state,1,11);
      const expanded = await transport.expandRelay(key, text(o.derpMapURL), true, 30000);
      if (flags & 4) await transport.pinRegion(key, expanded.regionID);
      state = expect(1,state,1,12);
      const addr = await transport.address(key);
      const privateKeyJSON = await transport.encodePrivateKey(key);
      state = expect(1,state,1,13);
      server = await transport.startServer(key, expanded, raw => {
        if (core.bc_web_step(1,20,5) === 20) o.onConnection(connection(raw.connection,raw.port));
      }, !!o.verbose);
      state = expect(1,state,1,20);
      let closed = false;
      return {addr, privateKeyJSON, close() {
        if (closed) return; closed = true; state = core.bc_web_step(1,state,4);
        transport.closeServer(server);
      }};
    } catch (error) {
      if (core.bc_web_cleanup(1,state) && server) transport.closeServer(server);
      throw error;
    }
  }
  async function tailcatDial(...args) {
    const o = args[0];
    const code = core.bc_web_dial_validate(args.length,isObject(o)?1:0,text(o?.addr).length);
    if (code) throw errorFor(2,code);
    let state=expect(2,0,1,30), client, raw;
    try {
      const saved=text(o.privateKey);
      const key=saved?await transport.parsePrivateKey(saved):await transport.newPrivateKey();
      state=expect(2,state,1,31);
      client=await transport.createClient({addr:text(o.addr),derpMapURL:text(o.derpMapURL),key,verbose:!!o.verbose});
      state=expect(2,state,1,32);
      const start=now();let last;
      for (;;) {
        const budget=Number(core.bc_web_retry_ms(BigInt(Math.max(0,Math.floor(now()-start)))));
        if (!budget) throw new Error("ping: "+(last?.message || "timed out"));
        try { await transport.ping(client,budget); state=expect(2,state,1,33);break; }
        catch(error) {last=error;state=expect(2,state,2,32);}
      }
      const port=core.bc_web_port(typeof o.port==="number"?1:0,BigInt(Number.isFinite(o.port)?Math.trunc(o.port):0));
      raw=await transport.dialTCP(client,port,Math.max(0,60000-(now()-start)));
      state=expect(2,state,1,20);
      return connection(raw,port,()=>transport.closeClient(client));
    } catch(error) {
      const cleanup=core.bc_web_cleanup(2,state);
      if(cleanup===3&&raw) transport.closeConnection(raw);
      if(cleanup&&client) transport.closeClient(client);
      throw error;
    }
  }
  return {tailcatListen,tailcatDial};
}

