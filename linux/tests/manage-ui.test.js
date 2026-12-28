"use strict";
// Minimal DOM/API fixture for management interactions; no browser or NCM backend.
const assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path"),vm=require("node:vm");
const root=path.join(__dirname,"../internal/web/assets"),model=require(path.join(root,"manage-model.js"));
const html=fs.readFileSync(path.join(root,"manage.html"),"utf8"),script=fs.readFileSync(path.join(root,"manage.js"),"utf8");
class NodeMock{
  constructor(tag="div"){this.tagName=tag.toUpperCase();this.children=[];this.dataset={};this.attrs={};this.listeners={};this.className="";this._text="";this.value="";this.hidden=false;this.disabled=false;this.checked=false;this.open=false;this.type="";}
  get textContent(){return this._text+this.children.map(c=>c.textContent).join("");}
  set textContent(s){this._text=String(s);this.children=[];}
  get classList(){return {add:(...x)=>{this.className=[...new Set([...this.className.split(" "),...x])].join(" ");},toggle:(name,on)=>{const s=new Set(this.className.split(" "));on?s.add(name):s.delete(name);this.className=[...s].join(" ");}};}
  append(...nodes){for(const n of nodes){if(n.tagName==="#FRAGMENT"){this.append(...n.children);continue;}n.parentElement=this;this.children.push(n);}}
  replaceChildren(...n){this._text="";this.children=[];this.append(...n);}
  addEventListener(name,f){(this.listeners[name]??=[]).push(f);}
  fire(name){for(const f of this.listeners[name]||[])f({target:this,preventDefault(){}});}
  setAttribute(k,v){this.attrs[k]=String(v);}
  reset(){}
  reportValidity(){return true;}
  showModal(){this.open=true;}
  close(){this.open=false;}
  querySelectorAll(selector){const found=[];function walk(n){if(selector==="input:checked"&&n.tagName==="INPUT"&&n.checked)found.push(n);n.children.forEach(walk);}walk(this);return found;}
  querySelector(selector){if(selector==="table")return this.table??=(new NodeMock("table"));return null;}
}
const ids={};
for(const match of html.matchAll(/<([a-z][a-z0-9-]*)\b[^>]*\bid="([^"]+)"[^>]*>/gi)){ids[match[2]]=new NodeMock(match[1]);}
ids["m-host"].parentElement=new NodeMock("label");ids["manage-status"].value="current";
const adminFilters=new NodeMock();
const doc={body:{dataset:{authenticated:"true"}},getElementById:id=>{assert.ok(ids[id],id);return ids[id];},createElement:t=>new NodeMock(t),createDocumentFragment:()=>new NodeMock("#fragment"),querySelector:s=>s===".admin-filters"?adminFilters:null,querySelectorAll:()=>[]};
const groups=[{id:1,name:"Default",enabled_count:0,disabled_count:0,archived_count:0}];
const monitors=[];let nextID=1,status=200;
const writes=[];
async function fetch(url,init){
  if(status===403)return {ok:false,status,json:async()=>({error:"Management requires loopback"})};
  let result;
  if(init.method==="GET")result=url.endsWith("/groups")?groups:url==="/api/sounds"?[{id:1,key:"default",name:"Default"},{id:2,key:"none",name:"No sound"},{id:3,key:"sound-test",name:"Database"}]:monitors;
  else{
    assert.equal(init.headers["X-NCM-Management"],"1");
    const body=JSON.parse(init.body);writes.push({url,method:init.method,body});
    if(url==="/api/admin/monitors"&&init.method==="POST")monitors.push({...body,id:nextID++,groups:groups.filter(g=>body.group_ids.includes(g.id)),group_name:groups.find(g=>g.id===body.group_ids[0]).name});
    else if(url.endsWith("/enabled")){const id=Number(url.split("/")[4]);monitors.find(m=>m.id===id).enabled=body.enabled;}
    else if(url.endsWith("/permanent")&&init.method==="DELETE"){const id=Number(url.split("/")[4]);monitors.splice(monitors.findIndex(m=>m.id===id),1);}
    else if(init.method==="DELETE"){const id=Number(url.split("/")[4]);const m=monitors.find(m=>m.id===id);m.enabled=false;m.archived_at_ms=123;}
    else if(url.endsWith("/restore")){const id=Number(url.split("/")[4]);const m=monitors.find(m=>m.id===id);m.enabled=false;delete m.archived_at_ms;}
    result={saved:true};
  }
  return {ok:true,status:200,json:async()=>result};
}
vm.runInNewContext(script,{NCMTableSort:require(path.join(root,"table-sort.js")),window:{NCMFormModel:model,location:{pathname:"/manage/monitors"},confirm:()=>true},document:doc,Node:NodeMock,fetch,AbortController,setTimeout:()=>1,clearTimeout:()=>{},console});
const settle=()=>new Promise(r=>setImmediate(r));
const rows=()=>ids["manage-rows"].children;
function click(label){
  const queue=[...rows()];while(queue.length){const n=queue.shift();if(n.tagName==="BUTTON"&&n.textContent===label){n.fire("click");return;}queue.push(...n.children);}
  throw new Error("Missing action "+label);
}
(async()=>{
  await settle();
  assert.equal(ids["management-panel"].hidden,false);
  assert.equal(rows().length,0);
  ids["add-record"].fire("click");assert.equal(ids["monitor-editor"].open,true);
  ids["m-sound"].value="sound-test";ids["m-name"].value="API Echo";ids["m-host"].value="127.0.0.1";ids["m-type"].value="tcp_request";ids["m-type"].fire("change");ids["m-port"].value="9010";
  const controls=[];const walk=n=>{if(n.dataset.optionKey)controls.push(n);n.children.forEach(walk);};walk(ids["protocol-fields"]);
  controls.find(c=>c.dataset.optionKey==="payload").value="PING";
  controls.find(c=>c.dataset.optionKey==="expected").value="PONG";
  ids["monitor-form"].fire("submit");await settle();
  assert.equal(monitors.length,1);assert.equal(ids["monitor-editor"].open,false);
  assert.deepEqual(writes[0].body.group_ids,[1]);assert.equal(writes[0].body.sound_name,"sound-test");assert.equal(JSON.parse(writes[0].body.options_json).payload,"PING");assert.equal(rows().length,1);
  click("Disable");ids["confirm-action"].fire("click");await settle();
  assert.equal(monitors[0].enabled,false);assert.equal(ids["disabled-count"].textContent,"1");
  click("Archive");ids["confirm-action"].fire("click");await settle();
  assert.equal(rows().length,0);assert.equal(ids["archived-count"].textContent,"0");assert.equal(ids["configured-count"].textContent,"0");
  ids["manage-status"].value="archived";ids["manage-status"].fire("change");assert.equal(rows().length,1);assert.equal(ids["configured-count"].textContent,"1");assert.equal(ids["archived-count"].textContent,"1");
  click("Restore");ids["confirm-action"].fire("click");await settle();
  assert.equal(monitors[0].archived_at_ms,undefined);assert.equal(monitors[0].enabled,false);
  // Verify combined group/search/status filters and sorting before pagination.
  groups.push({id:2,name:"LAB",enabled_count:28,disabled_count:1,archived_count:0});
  for(let i=1;i<=29;i++)monitors.push({id:100+i,name:"LAB "+i,group_name:"LAB",host:"127.0.0.1",port:i,type:"tcp",enabled:i!==29,interval_seconds:i,timeout_seconds:1});
  ids["manage-status"].value="all";ids["refresh-list"].fire("click");await settle();
  ids["manage-group"].value="LAB";ids["manage-group"].fire("change");
  assert.equal(ids["configured-count"].textContent,"29");assert.equal(ids["enabled-count"].textContent,"28");assert.equal(ids["disabled-count"].textContent,"1");assert.equal(rows().length,25);
  const sortButton=ids["manage-head"].children[0].children[4].children[0];
  sortButton.fire("click");assert.match(rows()[0].textContent,/1 sec interval/);
  sortButton.fire("click");assert.match(rows()[0].textContent,/29 sec interval/);
  ids["manage-search"].value="LAB 29";ids["manage-search"].fire("input");
  assert.equal(rows().length,1);assert.equal(ids["configured-count"].textContent,"1");assert.equal(ids["enabled-count"].textContent,"0");assert.equal(ids["disabled-count"].textContent,"1");
  click("Delete");ids["confirm-action"].fire("click");await settle();assert.equal(rows().length,0);assert.ok(writes.at(-1).url.endsWith("/permanent"));
  status=403;ids["refresh-list"].fire("click");await settle();
  assert.equal(ids["management-panel"].hidden,true);assert.match(ids["manage-notice"].textContent,/Administrator access required/);
  console.log("Management UI mock: create TCP echo, disable, archive, restore and remote access denial — PASS");
})().catch(err=>{console.error(err);process.exitCode=1;});
