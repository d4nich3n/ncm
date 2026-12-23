"use strict";
(()=>{
 const $=id=>document.getElementById(id),el=(tag,value,cls)=>{const n=document.createElement(tag);if(value!==undefined)n.textContent=String(value);if(cls)n.className=cls;return n;};
 const sorting=globalThis.NCMTableSort;let sort={key:"name",dir:"asc"};
 let list=[],selected=null,busy=false,playing=null,timer=null;
 function notice(t,tone="info"){const n=$("sound-notice");n.hidden=!t;n.className="notice "+tone;n.textContent=t||"";}
 async function api(path,method="GET",body){
  const o={method,credentials:"same-origin",cache:"no-store",headers:{Accept:"application/json"}};
  if(method!=="GET"){o.headers["Content-Type"]="application/json";o.headers["X-NCM-Management"]="1";o.body=JSON.stringify(body||{});}
  const r=await fetch(path,o);if(r.status===401){location.assign("/login");throw Error("Session expired");}
  const d=await r.json();if(!r.ok)throw Error(d.error||"Request failed");return d;
 }
 function sizes(n){return n===0?"—":n<1024?n+" B":n<1048576?(n/1024).toFixed(1)+" KiB":(n/1048576).toFixed(2)+" MiB";}
 function cell(tr,v){const td=el("td");if(v instanceof Node)td.append(v);else td.textContent=String(v);tr.append(td);}
 function button(label,work,disabled=false,cls="secondary"){const b=el("button",label,"btn "+cls);b.type="button";b.disabled=disabled;b.addEventListener("click",work);return b;}
 function stop(){clearTimeout(timer);if(playing){playing.pause();playing=null;}$("preview-stop").disabled=true;}
 async function preview(s){stop();const a=new Audio("/api/sounds/"+s.id+"/audio?v="+s.updated_at_ms);playing=a;a.volume=.5;$("preview-stop").disabled=false;
  a.addEventListener("ended",()=>{if(playing===a)stop();});a.addEventListener("error",()=>{if(playing===a){stop();notice("Audio cannot be decoded by your browser.","error");}});
  try{await a.play();if(playing!==a){a.pause();return;}notice("Playing: "+s.name);timer=setTimeout(stop,15000);}
  catch(e){if(playing===a){stop();notice("Unable to play "+s.name+": "+e.message,"error");}}
 }
 function render(){
  $("sound-count").textContent=list.length;$("sound-custom").textContent=list.filter(s=>!s.builtin&&s.size>0).length;$("sound-storage").textContent=sizes(list.reduce((n,s)=>n+s.size,0))==="—"?"0 B":sizes(list.reduce((n,s)=>n+s.size,0));
  sorting.header(document,$("sound-head"),[["Sound name","name"],["Audio file","file"],["Size","size"],["Assigned monitors","used"],["Actions"]],sort,key=>{sort=sorting.next(sort,key);render();});
  const rows=$("sound-rows");rows.replaceChildren();
  for(const s of sorting.rows(list,sort,{name:s=>s.name,file:s=>s.filename,size:s=>s.size,used:s=>s.used_by})){const tr=el("tr"),name=el("div");name.append(el("strong",s.name));if(s.builtin)name.append(el("small","Built-in"));else if(s.fallback)name.append(el("small","Legacy · plays default until replaced"));cell(tr,name);cell(tr,s.filename||"—");cell(tr,sizes(s.size));cell(tr,s.used_by);
   const actions=el("div",undefined,"sound-row-actions");actions.append(button("Preview",()=>preview(s),s.key==="none"),button("Edit",()=>open(s),s.builtin),button("Delete",()=>remove(s),s.builtin||s.used_by>0,"danger"));cell(tr,actions);rows.append(tr);
  }$("sound-empty").hidden=list.length>0;
 }
 async function load(message=""){try{list=await api("/api/sounds");render();notice(message);}catch(e){notice(e.message,"error");}}
 function open(s=null){stop();selected=s;$("sound-form").reset();$("sound-editor-title").textContent=s?"Edit sound":"Add sound";$("sound-name").value=s?.name||"";$("sound-file").required=!s;$("sound-file-hint").textContent=s?"Current file: "+(s.filename||"None")+". Leave empty to keep it. Max 2 MiB.":"PCM WAV or MP3, maximum 2 MiB. Playback is limited to 15 seconds.";$("sound-editor-message").textContent="";$("sound-editor").showModal();}
 async function remove(s){if(busy||!confirm("Delete sound '"+s.name+"'?"))return;busy=true;stop();try{await api("/api/admin/sounds/"+s.id,"DELETE");await load("Sound deleted.");}catch(e){notice(e.message,"error");}finally{busy=false;}}
 function read64(file){return new Promise((resolve,reject)=>{const r=new FileReader();r.onerror=()=>reject(Error("Could not read audio file"));r.onload=()=>resolve(String(r.result).split(",",2)[1]);r.readAsDataURL(file);});}
 $("sound-form").addEventListener("submit",async e=>{e.preventDefault();if(busy)return;busy=true;$("sound-save").disabled=true;$("sound-close").disabled=true;
  try{const payload={name:$("sound-name").value.trim()},file=$("sound-file").files[0];if(file){if(!file.size||file.size>2097152)throw Error("Select a non-empty audio file up to 2 MiB.");if(!/\.(wav|mp3)$/i.test(file.name))throw Error("Only PCM WAV and MP3 are supported.");payload.filename=file.name;payload.audio_base64=await read64(file);}else if(!selected)throw Error("Select an audio file.");
   await api("/api/admin/sounds"+(selected?"/"+selected.id:""),selected?"PUT":"POST",payload);$("sound-editor").close();await load(selected?"Sound updated.":"Sound added.");
  }catch(e){$("sound-editor-message").textContent=e.message;}finally{busy=false;$("sound-save").disabled=false;$("sound-close").disabled=false;}
 });
 $("sound-editor").addEventListener("cancel",e=>{if(busy)e.preventDefault();});
 $("sound-add").addEventListener("click",()=>open());$("sound-refresh").addEventListener("click",()=>load());$("preview-stop").addEventListener("click",stop);$("sound-close").addEventListener("click",()=>$("sound-editor").close());window.addEventListener("pagehide",stop);load();
})();
