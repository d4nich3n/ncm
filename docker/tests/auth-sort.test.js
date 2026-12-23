"use strict";
const assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path"),vm=require("node:vm");
const root=path.join(__dirname,"../internal/web/assets"),html=fs.readFileSync(path.join(root,"auth.html"),"utf8"),script=fs.readFileSync(path.join(root,"auth.js"),"utf8"),sorting=require(path.join(root,"table-sort.js"));
class NodeMock {
 constructor(){this.children=[];this.listeners={};this.attrs={};this._text="";}
 set textContent(t){this._text=String(t);this.children=[];}
 get textContent(){return this._text+this.children.map(c=>c.textContent).join("");}
 append(...nodes){this.children.push(...nodes);}
 replaceChildren(...nodes){this._text="";this.children=nodes;}
 addEventListener(k,f){this.listeners[k]=f;}
 setAttribute(k,v){this.attrs[k]=v;}
 fire(k){this.listeners[k]?.({preventDefault(){}});}
}
function run(page){
 const ids=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>[m[1],new NodeMock()]));
 const requests=[];
 const users=[{id:1,username:"user2",role:"operator",enabled:true,created_at_ms:2},{id:2,username:"user10",role:"admin",enabled:false,created_at_ms:1}];
 const fetch=async(url,options)=>{
  requests.push(url);
  if(page==="users"){if(options.method==="DELETE"){const id=Number(url.split("/").at(-1));users.splice(users.findIndex(u=>u.id===id),1);return {status:200,ok:true,json:async()=>({ok:true})};}return {status:200,ok:true,json:async()=>users};}
  const params=new URL(url,"https://ncm.test").searchParams;
  const offset=Number(params.get("offset"));
  const rows=[{timestamp_ms:2,actor:offset?"B":"A",action:"login",target:"session",outcome:"success",remote_ip:"127.0.0.1"}];
  return {status:200,ok:true,json:async()=>({rows,anchor:250,more:!offset})};
 };
 vm.runInNewContext(script,{NCMTableSort:sorting,document:{body:{dataset:{page,user:"user10"}},getElementById:k=>ids[k],createElement:()=>new NodeMock(),querySelectorAll:()=>[]},Node:NodeMock,location:{assign(){}},URLSearchParams,Date,fetch,window:{confirm:()=>true},console});
 return {ids,requests};
}
const settle=()=>new Promise(r=>setImmediate(r));
(async()=>{
 let {ids,requests}=run("users");await settle();
 assert.match(ids["user-rows"].children[0].textContent,/user2/);
 ids["users-head"].children[0].children[0].children[0].fire("click");
 assert.match(ids["user-rows"].children[0].textContent,/user10/);
 assert.equal(ids["users-head"].children[0].children[0].attrs["aria-sort"],"descending");
 assert.equal(ids["user-rows"].children[0].children.at(-1).children[0].children[1].disabled,true);
 ids["user-rows"].children[1].children.at(-1).children[0].children[1].fire("click");await settle();
 assert.equal(ids["user-rows"].children.length,1);assert.ok(requests.includes("/api/admin/users/1"));
 ({ids,requests}=run("audit"));await settle();
 assert.ok(requests[0].includes("sort=time&dir=desc&offset=0&anchor=0"));
 ids["audit-more"].fire("click");await settle();
 assert.ok(requests.at(-1).includes("offset=1&anchor=250"));assert.equal(ids["audit-rows"].children.length,2);
 ids["audit-head"].children[0].children[1].children[0].fire("click");await settle();
 assert.ok(requests.at(-1).includes("sort=actor&dir=asc&offset=0&anchor=0"));assert.equal(ids["audit-rows"].children.length,1);
 console.log("Users and audit: sortable headers, snapshot pagination and reset — PASS");
})().catch(e=>{console.error(e);process.exitCode=1});
