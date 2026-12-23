"use strict";
const assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path"),vm=require("node:vm");
const dir=path.join(__dirname,"../internal/web/assets"),html=fs.readFileSync(path.join(dir,"incidents.html"),"utf8"),script=fs.readFileSync(path.join(dir,"incidents.js"),"utf8");
class Mock {
 constructor(tag){this.tag=tag;this.children=[];this.listeners={};this.value="";this.hidden=false;this.open=false;this._text="";this.classList={add:()=>{}};}
 set textContent(v){this._text=String(v);this.children=[];}
 get textContent(){return this._text+this.children.map(c=>c.textContent||"").join("");}
 append(...n){this.children.push(...n);}
 replaceChildren(...n){this.children=n;this._text="";}
 addEventListener(k,f){this.listeners[k]=f;}
 fire(k){this.listeners[k]?.({preventDefault(){}});}
 setAttribute(){}
 showModal(){this.open=true;}
 close(){this.open=false;this.fire("close");}
 querySelector(){return this.button??=new Mock("button");}
}
function run(view){
 const ids={};for(const m of html.matchAll(/<([a-z][a-z0-9-]*)\b[^>]*\bid="([^"]+)"/gi))ids[m[2]]=new Mock(m[1]);
 const e={id:1,kind:"incident",monitor_id:4,name:"MySQL",group:"Production",type:"tcp",host:"10.0.0.1",port:3306,started_at_ms:Date.now()-5000,recovered_at_ms:null,closed_at_ms:null,closure_reason:"",reason:"timeout",acknowledged_at_ms:null,acknowledged_by:"",failures:0};
 const requests=[],notes=[];
 const fetch=async (url,opt)=>{
   requests.push({url,opt});
   let data;
   if(url.endsWith("/ack")){e.acknowledged_at_ms=Date.now();e.acknowledged_by="operator";data={ok:true};}
   else if(url.endsWith("/notes")){notes.push({id:1,created_at_ms:Date.now(),actor:"operator",note:JSON.parse(opt.body).note});data={ok:true};}
   else if(url==="/api/incidents/1")data={event:e,notes,more:false};
   else if(url.endsWith("/flapping"))data=[{...e,episodes:3,transients:2,incidents:1,last_recovery_ms:Date.now()}];
   else if(view==="transient")data={total:1,acknowledged:0,rows:[{...e,kind:"transient",recovered_at_ms:Date.now(),failures:2}]};
   else data={total:1,acknowledged:e.acknowledged_at_ms?1:0,rows:[e]};
   return {ok:true,status:200,json:async()=>data};
 };
 vm.runInNewContext(script,{NCMTableSort:require(path.join(dir,"table-sort.js")),Node:Mock,document:{getElementById:k=>{assert.ok(ids[k],k);return ids[k];},createElement:t=>new Mock(t),querySelectorAll:()=>[]},location:{search:"?view="+view,assign(){}},URLSearchParams,Date,fetch,setInterval:()=>1,setTimeout:()=>1,console});
 return {ids,requests};
}
const settle=()=>new Promise(r=>setImmediate(r));
(async()=>{
 let {ids,requests}=run("active");await settle();
 assert.equal(ids.total.textContent,"1");assert.match(ids.rows.textContent,/MySQL.*OPEN.*PENDING/);
 ids.head.children[0].children[1].children[0].fire("click");await settle();assert.ok(requests.at(-1).url.includes("sort=name&dir=asc"));
 ids.head.children[0].children[1].children[0].fire("click");await settle();assert.ok(requests.at(-1).url.includes("sort=name&dir=desc"));
 const detail=ids.rows.children[0].children.at(-1).children[0];detail.fire("click");await settle();
 assert.equal(ids.detail.open,true);assert.equal(ids.acknowledge.hidden,false);
 ids.acknowledge.fire("click");await settle();
 assert.equal(ids.acknowledge.hidden,true);assert.match(ids.timeline.textContent,/Acknowledged by operator/);
 ids.note.value="Checking connectivity";ids["note-form"].fire("submit");await settle();
 assert.match(ids.notes.textContent,/Checking connectivity/);
 assert.ok(requests.some(r=>r.url.endsWith("/ack")&&r.opt.headers["X-NCM-Management"]==="1"));
 ids.search.value="Router";ids.apply.fire("click");await settle();assert.ok(requests.some(r=>r.url.includes("search=Router")));
 ({ids}=run("transient"));await settle();assert.match(ids.rows.textContent,/TRANSIENT/);assert.equal(ids["ack-metric"].hidden,true);
 ({ids}=run("flapping"));await settle();assert.match(ids.rows.textContent,/FLAPPING/);assert.equal(ids.export.hidden,true);
 console.log("Incident UI mock: filters, detail, acknowledgment, notes, transient and flapping — PASS");
})().catch(e=>{console.error(e);process.exitCode=1;});
