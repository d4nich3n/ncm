"use strict";
const assert=require("node:assert/strict"),fs=require("node:fs"),vm=require("node:vm"),path=require("node:path");
const root=path.join(__dirname,"../internal/web/assets");
const Queue=require(path.join(root,"alert-model.js"));
const script=fs.readFileSync(path.join(root,"alerts.js"),"utf8");
class NodeMock{
 constructor(){this.value="";this.textContent="";this.dataset={};this.listeners={};this.children=[];this.disabled=false;}
 addEventListener(k,f){this.listeners[k]=f;}
 fire(k){this.listeners[k]?.({target:this});}
 append(n){this.children.push(n);if(this.children.length===1)this.value=n.value;}
 replaceChildren(){this.children=[];}
 get options(){return this.children;}
 get selectedIndex(){return this.children.findIndex(x=>x.value===this.value);}
}
const ids=Object.fromEntries(["alert-enable","alert-mute","alert-test","alert-test-select","alert-volume","alert-volume-value","alert-state"].map(id=>[id,new NodeMock()]));
const defaultOption=new NodeMock();defaultOption.value="0";ids["alert-test-select"].append(defaultOption);
let now=100000,rows=[],unavailable=false,instance,blockedOnce=true;
const listeners={},prefs=new Map();
const played=[];
class AudioMock{
 constructor(){instance=this;this.paused=true;this.src="";}
 play(){if(blockedOnce){blockedOnce=false;const e=new Error("autoplay");e.name="NotAllowedError";return Promise.reject(e);}this.paused=false;played.push(this.src);return Promise.resolve();}
 pause(){this.paused=true;}
 end(){this.paused=true;this.onended?.();}
}
const timers=new Map();
const row=(id,sound=1)=>({incident_id:id,monitor_id:id,name:"Target "+id,sound_id:sound,sound_name:"Default",sound_updated_at_ms:0});
const fetch=async url=>{
 if(url==="/api/sounds")return {ok:true,status:200,json:async()=>[{id:1,key:"default",name:"Default",updated_at_ms:0}]};
 assert.equal(url,"/api/alerts/sound");
 return {ok:!unavailable,status:unavailable?503:200,json:async()=>rows};
};
vm.runInNewContext(script,{
 window:{NCMAlertQueue:Queue,addEventListener(){}},document:{getElementById:id=>ids[id],createElement:()=>new NodeMock(),addEventListener(k,f){listeners[k]=f;}},
 navigator:{},localStorage:{getItem:k=>prefs.get(k)??null,setItem:(k,v)=>prefs.set(k,v)},location:{assign(){}},
 Audio:AudioMock,Date:{now:()=>now},fetch,AbortController,setInterval:(fn,ms)=>{timers.set(ms,fn);},
 setTimeout:()=>1,clearTimeout(){},console
});
const settle=()=>new Promise(r=>setImmediate(r));
(async()=>{
 await settle();
 rows=[row(1),row(2,3)];
 timers.get(5000)();await settle();
 assert.equal(played.length,0);assert.match(ids["alert-state"].textContent,/click dashboard/);
 listeners.pointerdown({target:{}});await settle();
 assert.match(played[0],/\/api\/sounds\/1\/audio/);
 instance.end();await settle();assert.match(played[1],/\/api\/sounds\/3\/audio/);
 assert.equal(played.length,2);
 rows=[];timers.get(5000)();await settle();assert.equal(instance.paused,true,"ack/recovery stops active audio");
 now+=31000;timers.get(500)();await settle();assert.equal(played.length,2);
 rows=[row(3)];ids["alert-mute"].fire("click");timers.get(5000)();await settle();assert.equal(played.length,2);
 ids["alert-mute"].fire("click");await settle();assert.equal(played.length,3);
 instance.end();now+=29000;timers.get(5000)();await settle();assert.equal(played.length,3);
 now+=1001;timers.get(500)();await settle();assert.equal(played.length,4);
 unavailable=true;timers.get(5000)();await settle();assert.equal(instance.paused,true,"server error stops the stale alarm");
 assert.match(ids["alert-state"].textContent,/unavailable/);
 ids["alert-enable"].fire("click");assert.equal(prefs.get("ncm.sound.enabled"),"false");
 console.log("Alert controller: default enabled, autoplay retry, preference saved, sequential audio, mute, ACK/recovery removal, repetition and stale-state stop — PASS");
})().catch(e=>{console.error(e);process.exitCode=1;});
