"use strict";
const assert=require("node:assert/strict"),fs=require("node:fs"),vm=require("node:vm"),path=require("node:path");
const root=path.join(__dirname,"../internal/web/assets"),html=fs.readFileSync(path.join(root,"sounds.html"),"utf8"),script=fs.readFileSync(path.join(root,"sounds.js"),"utf8");
class Mock{
 constructor(){this.children=[];this.listeners={};this._text="";this.files=[];this.value="";this.hidden=false;this.disabled=false;this.open=false;}
 set textContent(t){this._text=String(t);this.children=[];}
 get textContent(){return this._text+this.children.map(c=>c.textContent).join("");}
 append(...n){this.children.push(...n);}
 replaceChildren(...n){this._text="";this.children=n;}
 setAttribute(){}
 addEventListener(k,f){this.listeners[k]=f;}
 fire(k){return this.listeners[k]?.({preventDefault(){}});}
 reset(){ids["sound-file"].files=[];ids["sound-name"].value="";}
 showModal(){this.open=true;}
 close(){this.open=false;}
}
const ids=Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(m=>[m[1],new Mock()]));
const rows=[{id:1,key:"default",name:"Default",filename:"default.wav",size:0,builtin:true,used_by:4,updated_at_ms:0},{id:2,key:"none",name:"No sound",filename:"",size:0,builtin:true,used_by:0,updated_at_ms:0}];
const calls=[];
const fetch=async(url,opt)=>{
 calls.push({url,opt});let result;
 if(opt.method==="GET")result=rows;
 else if(opt.method==="POST"){
  const body=JSON.parse(opt.body);rows.push({id:3,key:"sound-new",name:body.name,filename:body.filename,size:32,builtin:false,used_by:0,updated_at_ms:1});result={id:3};
 }else if(opt.method==="PUT"){rows[2].name=JSON.parse(opt.body).name;result={ok:true};}
 else if(opt.method==="DELETE"){rows.splice(2,1);result={ok:true};}
 return {status:200,ok:true,json:async()=>result};
};
class FileReader{readAsDataURL(){this.result="data:audio/wav;base64,QUJDRA==";this.onload();}}
class Audio{addEventListener(){}play(){return Promise.resolve();}pause(){}}
vm.runInNewContext(script,{NCMTableSort:require(path.join(root,"table-sort.js")),document:{getElementById:k=>ids[k],createElement:()=>new Mock()},Node:Mock,location:{assign(){}},fetch,FileReader,Audio,confirm:()=>true,window:{addEventListener(){}},setTimeout:()=>1,clearTimeout(){},console});
const settle=()=>new Promise(r=>setImmediate(r));
(async()=>{
 await settle();assert.equal(ids["sound-count"].textContent,"2");
 assert.equal(ids["sound-rows"].children[0].children.at(-1).children[0].children[1].disabled,true);
 ids["sound-add"].fire("click");ids["sound-name"].value="Database";ids["sound-file"].files=[{name:"db.wav",size:32}];await ids["sound-form"].fire("submit");await settle();
 assert.equal(ids["sound-count"].textContent,"3");
 const sent=calls.find(c=>c.opt.method==="POST");assert.equal(JSON.parse(sent.opt.body).audio_base64,"QUJDRA==");assert.equal(sent.opt.headers["X-NCM-Management"],"1");
 const actions=()=>ids["sound-rows"].children.find(r=>/database/i.test(r.children[0].textContent)).children.at(-1).children[0].children;
 const size=ids["sound-head"].children[0].children[2].children[0];size.fire("click");size.fire("click");assert.match(ids["sound-rows"].children[0].textContent,/Database/);
 actions()[1].fire("click");ids["sound-name"].value="New database";await ids["sound-form"].fire("submit");await settle();assert.match(ids["sound-rows"].textContent,/New database/);
 await actions()[2].fire("click");await settle();assert.equal(ids["sound-count"].textContent,"2");
 console.log("Sounds UI: protected builtins, upload, rename, delete and CSRF header — PASS");
})().catch(e=>{console.error(e);process.exitCode=1;});
