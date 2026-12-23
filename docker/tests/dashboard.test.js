"use strict";
// Dependency-free Node test of dashboard DOM interactions and mocked API responses.
// It tests UI logic, not browser rendering or the running Go backend.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const root = path.join(__dirname, "..", "internal", "web", "assets");
const html = fs.readFileSync(path.join(root,"index.html"),"utf8");
const script = fs.readFileSync(path.join(root,"dashboard.js"),"utf8");

let document;
class NodeMock {
  constructor(tag = "div", value = "") {
    this.tagName = tag.toUpperCase();
    this.children = [];
    this._text = "";
    this.className = "";
    this.dataset = {};
    this.attrs = {};
    this.listeners = {};
    this.value = value;
    this.disabled = false;
    this.open = false;
  }
  get classList() {
    const self = this;
    const get = () => new Set(self.className.split(/\s+/).filter(Boolean));
    const put = values => { self.className = [...values].join(" "); };
    return {
      add: (...names) => { const s=get(); names.forEach(n=>s.add(n)); put(s); },
      remove: (...names) => { const s=get(); names.forEach(n=>s.delete(n)); put(s); },
      toggle: (name, force) => { const s=get(); const add=force??!s.has(name); add?s.add(name):s.delete(name); put(s); return add; },
      contains: name=>get().has(name)
    };
  }
  set textContent(value) { this._text=String(value); this.children=[]; }
  get textContent() { return this._text+this.children.map(n=>typeof n==="string"?n:n.textContent).join(""); }
  append(...nodes) {
    for(const node of nodes) {
      if (node instanceof NodeMock && node.tagName==="#FRAGMENT") this.children.push(...node.children);
      else this.children.push(node);
    }
  }
  replaceChildren(...nodes) { this._text=""; this.children=[]; this.append(...nodes); }
  setAttribute(name,value){ this.attrs[name]=String(value); }
  removeAttribute(name){ delete this.attrs[name]; }
  toggleAttribute(name,force){ const has=Object.hasOwn(this.attrs,name); const on=force??!has; if(on)this.attrs[name]="";else delete this.attrs[name];return on; }
  addEventListener(name,fn){ (this.listeners[name]??=[]).push(fn); }
  fire(name){ for(const fn of this.listeners[name]||[])fn({target:this}); }
  showModal(){ this.open=true; }
  close(){ this.open=false; }
  focus(){ document.activeElement=this; }
  querySelectorAll(selector) {
    const matches=[];
    const walk=node=>{
      if(!(node instanceof NodeMock))return;
      if(selector==="button[data-monitor-id]"&&node.tagName==="BUTTON"&&node.dataset.monitorId!==undefined) matches.push(node);
      node.children.forEach(walk);
    };
    this.children.forEach(walk); return matches;
  }
}

const ids = {};
for (const match of html.matchAll(/<([a-z][a-z0-9-]*)\b[^>]*\bid="([^"]+)"[^>]*>/gi)) {
  ids[match[2]]=new NodeMock(match[1]);
}
for (const [id,value] of Object.entries({
  "status-filter":"ALL","group-filter":"","type-filter":"","sort-filter":"problem","search":"","page-size":"25","refresh-rate":"5"
})) ids[id].value=value;
const cards = ["ALL","UP","DOWN","UNKNOWN"].map(s=>{const n=new NodeMock("button");n.dataset.state=s;return n;});
document = {
  getElementById:id=>{assert.ok(ids[id],"missing HTML id: "+id);return ids[id];},
  createElement:tag=>new NodeMock(tag),
  createTextNode:text=>String(text),
  createDocumentFragment:()=>new NodeMock("#fragment"),
  querySelectorAll:selector=>{assert.equal(selector,".metric");return cards;},
  activeElement:null
};

const now = new Date().toISOString();
let monitors = Array.from({length:30},(_,i)=>({
  id:i+1, name:i===0?"Router VIP":i===1?"Payment echo":i===2?"DNS unknown":"Monitor "+String(i+1).padStart(2,"0"),
  group:i<3?"Production":"LAB",type:i===1?"tcp_request":"tcp",
  target:"127.0.0.1:"+String(18000+i),
  state:i<2?"DOWN":i===2?"UNKNOWN":"UP",
  consecutive_failures:i<2?3:i===3?1:0,consecutive_successes:i===1?1:i>=3&&i!==3?2:0,
  failure_threshold:3,recovery_threshold:2,interval_seconds:5,timeout_seconds:2,
  last_check:i===2?undefined:now,last_latency_ms:i===2?undefined:i,
  last_error:i<2?"RESPONSE_TIMEOUT":i===3?"CONNECT_FAILED":undefined,incident_id:i<2?i+10:undefined
}));
let statusFailure = false, healthFailure = false, healthDegraded = false;
const fetch = async url => {
  if (url==="/api/status") {
    if(statusFailure)return {ok:false,status:503,json:async()=>({error:"offline"})};
    return {ok:true,status:200,json:async()=>monitors};
  }
  assert.equal(url,"/healthz");
  if(healthFailure)throw Error("offline");
  return {
    ok:!healthDegraded,status:healthDegraded?503:200,
    json:async()=>({status:healthDegraded?"degraded":"ok",database:healthDegraded?"error":"ok",monitoring:"running",version:"0.4.0",monitor_count:monitors.length})
  };
};
let timerSequence=0;
vm.runInNewContext(script,{NCMTableSort:require(path.join(root,"table-sort.js")),
  document,fetch,AbortController,Intl,Date,console,
  setTimeout:()=>++timerSequence,clearTimeout:()=>{}
});
const settle = () => new Promise(resolve=>setImmediate(resolve));
const read = id=>ids[id].textContent;
const rows = ()=>ids["monitor-rows"].children;
const click = id=>ids[id].fire("click");

(async()=>{
  await settle();
  assert.equal(read("total-count"),"30");
  assert.equal(read("up-count"),"27");
  assert.equal(read("down-count"),"2");
  assert.equal(read("unknown-count"),"1");
  assert.equal(rows().length,25);
  assert.match(rows()[0].textContent,/Payment echo|Router VIP/);
  assert.match(read("attention-strip"),/below the incident threshold/);
  assert.match(read("attention-strip"),/awaiting recovery/);
  assert.equal(read("server-label"),"Engine online");
  click("next-page");
  assert.equal(rows().length,5);
  assert.equal(read("page-label"),"2 / 2");
  click("prev-page");

  cards[2].fire("click");
  assert.equal(rows().length,2);
  assert.equal(read("total-count"),"2");assert.equal(read("up-count"),"0");assert.equal(read("nav-problem-count"),"2");
  assert.equal(read("monitor-title"),"Active problems");
  ids.search.value="payment";ids.search.fire("input");
  assert.equal(rows().length,1);
  assert.match(rows()[0].textContent,/Payment echo/);assert.equal(read("total-count"),"1");assert.equal(read("down-count"),"1");
  const details=ids["monitor-rows"].querySelectorAll("button[data-monitor-id]")[0];
  details.fire("click");
  assert.equal(ids["detail-dialog"].open,true);
  assert.equal(read("dialog-title"),"Payment echo");
  assert.match(read("dialog-content"),/RESPONSE_TIMEOUT/);
  click("close-dialog");
  assert.equal(ids["detail-dialog"].open,false);

  click("nav-dashboard");
  ids["group-filter"].value="Production";ids["group-filter"].fire("change");
  assert.equal(rows().length,3);assert.equal(read("total-count"),"3");
  ids["type-filter"].value="tcp_request";ids["type-filter"].fire("change");
  assert.equal(rows().length,1);
  click("clear-filters");
  assert.equal(rows().length,25);
  const latency=ids["dashboard-head"].children[0].children[4].children[0];
  latency.fire("click");assert.match(rows()[0].textContent,/Router VIP/);
  latency.fire("click");assert.match(rows()[0].textContent,/Monitor 30/);
  assert.equal(read("total-count"),"30");click("clear-filters");
  click("health-button");
  assert.match(read("dialog-content"),/0\.4\.0/);
  click("close-dialog");

  statusFailure=true;
  click("refresh-button");
  await settle();
  assert.match(read("connection-banner"),/last successful snapshot/);
  assert.equal(read("data-label"),"Stale snapshot");
  assert.equal(read("total-count"),"30");
  statusFailure=false;healthDegraded=true;
  click("refresh-button");await settle();
  assert.match(read("connection-banner"),/degraded system health/);
  healthDegraded=false;healthFailure=true;
  click("refresh-button");await settle();
  assert.match(read("connection-banner"),/health endpoint is unavailable/);
  healthFailure=false;
  click("refresh-button");await settle();
  ids["refresh-rate"].value="0";ids["refresh-rate"].fire("change");
  assert.match(read("connection-banner"),/Auto-refresh paused/);
  ids["refresh-rate"].value="5";ids["refresh-rate"].fire("change");
  assert.equal(ids["connection-banner"].classList.contains("hidden"),true);

  monitors=[];
  click("refresh-button");await settle();
  assert.equal(read("total-count"),"0");
  assert.match(read("empty-state"),/No enabled monitors/);
  assert.equal(rows().length,0);
  console.log("Dashboard UI logic: counters, pagination, status/search/group/type filters, monitor/system details, stale data, degraded health, paused refresh, empty data — PASS");
})().catch(err=>{console.error(err);process.exitCode=1;});
