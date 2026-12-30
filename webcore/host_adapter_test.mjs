import fs from 'node:fs';
import assert from 'node:assert/strict';
import {createBloodcatBrowserHost} from './host_adapter.mjs';
const m=new WebAssembly.Module(fs.readFileSync(process.argv[2]));
const c=new WebAssembly.Instance(m,{}).exports;
let trace=[], clock=0, pings=0, clientClosed=0, serverClosed=0, connClosed=0, callback;
const host={
 now:()=>clock,
 async parsePrivateKey(raw){trace.push("parse");if(raw==="bad")throw Error("invalid fixture");return {pskZero:true};},
 async newPrivateKey(){trace.push("generate");return {pskZero:true};},
 async ensurePresharedKey(k){trace.push("migrate");k.pskZero=false;},
 async expandRelay(){trace.push("expand");return {regionID:1};},
 async pinRegion(){trace.push("pin");},
 async address(){return "tcfixture";},
 async encodePrivateKey(){return "{fixture}";},
 async startServer(k,r,cb){trace.push("server");callback=cb;return {};},
 closeServer(){serverClosed++;},
 async createClient(){trace.push("client");return {};},
 async ping(cl,ms){assert(ms<=5000);pings++;clock+=20;if(pings===1)throw Error("retry");},
 async dialTCP(cl,p){assert.equal(p,1);return {};},
 async read(){return {status:6,bytes:new Uint8Array(0)};},
 async write(raw,b){trace.push("write:"+b.length);},
 async closeWrite(){trace.push("fin");},
 closeConnection(){connClosed++;},closeClient(){clientClosed++;},
};
const api=createBloodcatBrowserHost(c,host);
await assert.rejects(api.tailcatListen(),/options object/);
await assert.rejects(api.tailcatListen({derpMapURL:""}),/onConnection/);
await assert.rejects(api.tailcatListen({onConnection(){}}),/derpMapURL/);
let incoming;
const s=await api.tailcatListen({derpMapURL:"http://127.0.0.1:1",onConnection:c=>incoming=c});
assert.equal(s.addr,"tcfixture");assert.deepEqual(trace.slice(0,5),["generate","migrate","expand","pin","server"]);
callback({connection:{},port:22});assert.equal(incoming.port,22);incoming.close();
s.close();s.close();assert.equal(serverClosed,1);
trace=[];
const conn=await api.tailcatDial({addr:"tcfixture",privateKey:"fixture"});
assert.equal(conn.port,1);assert.equal(pings,2);assert.equal(await conn.read(),null);
await conn.write(new Uint8Array([1,2]));await conn.closeWrite();conn.close();conn.close();assert.equal(clientClosed,1);
await assert.rejects(api.tailcatDial({}),/addr is required/);
assert.equal(c.bc_web_step(2,32,2),32);assert.equal(c.bc_web_cleanup(2,33),2);
console.log("PASS: native WASM browser policy state machine and asynchronous host adapter on synthetic transport");

