"use strict";
(()=>{
 const $=id=>document.getElementById(id);
 if(!$("alert-enable"))return;
 const queue=new window.NCMAlertQueue(30000),audio=new Audio(),enable=$("alert-enable"),mute=$("alert-mute"),test=$("alert-test"),select=$("alert-test-select");
 let enabled=false,muted=false,playing=null,playToken=0,playTimer=null,syncBusy=false,lastSync=0,epoch=0,releaseLock=null,lockPending=false;
 let volume=50,wanted=true,blocked=false;
 try{wanted=localStorage.getItem("ncm.sound.enabled")!=="false";}catch(_){}
 function prefer(value){wanted=value;try{localStorage.setItem("ncm.sound.enabled",String(value));}catch(_){}}
 function activateOnGesture(event){if(event?.target===enable||event?.target===test)return;if(wanted&&blocked&&!lockPending){blocked=false;queue.last.clear();pump();void sync();status();}}
 
 try{const stored=localStorage.getItem("ncm.sound.volume");if(stored!==null&&Number.isFinite(Number(stored)))volume=Math.max(0,Math.min(100,Number(stored)));}catch(_){}
 function setVolume(v){volume=Number(v);audio.volume=volume/100;$("alert-volume").value=String(volume);$("alert-volume-value").textContent=volume+"%";try{localStorage.setItem("ncm.sound.volume",String(volume));}catch(_){}}
 setVolume(volume);
 function state(message,tone=""){const n=$("alert-state");n.textContent=message;n.dataset.state=tone;}
 function controls(){enable.textContent=wanted?"Disable sound":"Enable sound";mute.disabled=!enabled;mute.textContent=muted?"Unmute":"Mute";}
 function status(){
  controls();
  if(wanted&&blocked){state("Sound enabled · click dashboard to allow browser audio","error");return;}
  if(!enabled&&wanted){state("Sound enabled · waiting for audio access","muted");return;}
  if(!enabled){state(playing?"Playing test sound · alerts disabled":"Disabled · Enable audio to receive DOWN alerts");return;}
  if(muted){state("Muted · "+queue.count+" eligible incident(s)","muted");return;}
  if(!lastSync||Date.now()-lastSync>15000){state("Waiting for server alert state","error");return;}
  if(playing?.row){state("Playing "+playing.row.name+" · "+playing.row.sound_name,"active");return;}
  if(playing){state("Testing sound","active");return;}
  state("Enabled · "+queue.count+" unacknowledged alert(s) · repeat 30s","active");
 }
 function stop(){
  ++playToken;clearTimeout(playTimer);audio.onended=null;audio.onerror=null;audio.pause();playing=null;
 }
 function disable(){
  enabled=false;muted=false;lastSync=0;++epoch;queue.clear();stop();
  if(releaseLock){const release=releaseLock;releaseLock=null;release();}
  controls();
 }
 // Use a single audio element; never start a second alarm until the first ends.
 async function play(url,row=null){
  stop();const token=playToken;
  playing={row};audio.src=url;audio.volume=volume/100;
  function finish(){if(playToken!==token)return;stop();status();pump();}
  audio.onended=finish;
  audio.onerror=()=>{if(playToken!==token)return;stop();state("Audio file could not be played by this browser","error");};
  playTimer=setTimeout(finish,15000);
  try{await audio.play();if(playToken!==token)return false;status();return true;}
  catch(e){
   if(playToken!==token)return false;stop();
   if(e.name==="NotAllowedError"){blocked=true;queue.last.clear();status();}
   else{state("Sound playback failed: "+e.message,"error");}
   return false;
  }
 }
 function soundURL(id,updated=0){return id>0?"/api/sounds/"+id+"/audio?v="+updated:"/assets/default.wav";}
 function pump(){
  if(!enabled||blocked||muted||playing||!lastSync)return;
  const now=Date.now();if(now-lastSync>15000){queue.clear();lastSync=0;stop();state("Alert state stale · waiting for server","error");return;}
  const row=queue.next(now);if(!row)return;
  queue.mark(row,now);void play(soundURL(row.sound_id,row.sound_updated_at_ms),row);
 }
 async function get(path,signal){
  const r=await fetch(path,{cache:"no-store",credentials:"same-origin",signal,headers:{Accept:"application/json"}});
  if(r.status===401){disable();location.assign("/login");throw Error("Session expired");}
  if(!r.ok)throw Error("Server returned HTTP "+r.status);
  return r.json();
 }
 async function sync(){
  if(!enabled||syncBusy)return;
  const run=epoch;syncBusy=true;
  const controller=new AbortController(),timeout=setTimeout(()=>controller.abort(),8000);
  try{
   const rows=await get("/api/alerts/sound",controller.signal);
   if(!enabled||run!==epoch)return;if(!Array.isArray(rows))throw Error("Invalid alert response");
   queue.replace(rows);lastSync=Date.now();
   if(playing?.row&&!queue.contains(playing.row))stop();
   status();pump();
  }catch(e){
   if(enabled&&run===epoch){lastSync=0;queue.clear();if(playing?.row)stop();state("Alert state unavailable · retrying","error");}
  }finally{clearTimeout(timeout);syncBusy=false;}
 }
 async function loadSounds(){
  try{const list=await get("/api/sounds");if(!Array.isArray(list))return;const previous=select.value;select.replaceChildren();
   for(const s of list){if(s.key==="none")continue;const o=document.createElement("option");o.value=String(s.id);o.textContent=s.name;o.dataset.updated=String(s.updated_at_ms);select.append(o);}
   if([...select.options].some(o=>o.value===previous))select.value=previous;
  }catch(_){}
 }
 function startAlerts(){
  enabled=true;muted=false;queue.clear();lastSync=0;++epoch;controls();void sync();
 }
 // Web Locks prevents overlapping dashboard alert loops in supporting browsers.
 // No external services; on browsers without the API, use one dashboard tab.
 function acquire(){
  if(!navigator.locks){startAlerts();return;}
  lockPending=true;enable.disabled=true;
  navigator.locks.request("ncm-sound-alerts",{ifAvailable:true},async lock=>{
   lockPending=false;enable.disabled=false;
   if(!lock){disable();state("Audio alerts enabled in another dashboard tab","muted");return;}
   if(!wanted)return;
   startAlerts();
   await new Promise(resolve=>{releaseLock=resolve;});
  }).catch(()=>{lockPending=false;enable.disabled=false;startAlerts();});
 }
 enable.addEventListener("click",()=>{
  if(wanted){prefer(false);blocked=false;disable();status();return;}if(lockPending)return;
  prefer(true);blocked=false;
  // First user gesture plays a short built-in test and unlocks audio.
  // Server alerts begin only after the successful gesture and lock acquisition.
  enable.disabled=true;state("Enabling audio…");
  acquire();
 });
 mute.addEventListener("click",()=>{if(!enabled)return;muted=!muted;if(muted){stop();}else{queue.last.clear();void sync();pump();}status();});
 test.addEventListener("click",()=>{if(playing?.row){state("An incident alert is playing; try after it finishes.","muted");return;}
  const option=select.options[select.selectedIndex];if(wanted){blocked=false;queue.last.clear();}void play(soundURL(Number(option?.value||0),Number(option?.dataset.updated||0)));});
 $("alert-volume").addEventListener("input",e=>setVolume(e.target.value));
 setInterval(()=>{if(wanted&&!enabled&&!lockPending)acquire();else void sync();},5000);
 setInterval(()=>{if(enabled&&lastSync&&Date.now()-lastSync>15000){queue.clear();lastSync=0;if(playing?.row)stop();state("Alert state stale · waiting for server","error");}pump();},500);
 window.addEventListener("pagehide",disable);
 document.addEventListener("visibilitychange",()=>{if(!document.hidden&&enabled)void sync();});
 controls();void loadSounds();if(wanted)acquire();else status();
 // Autoplay is gated by the browser. Retry the actual pending alert directly
 // inside a trusted gesture, never manufacture a gesture or silently claim sound.
 document.addEventListener("pointerdown",activateOnGesture);
 document.addEventListener("keydown",activateOnGesture);
 
})();
