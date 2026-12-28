"use strict";
(()=>{
 const $=id=>document.getElementById(id), root="/api/incidents";
 const views={
 active:["Active incidents","Confirmed connectivity problems awaiting recovery."],
 history:["Incident history","Recovered and administratively closed incidents."],
 transient:["Transient failures","Completed failure streaks below the configured threshold. No incident or sound alert."],
 flapping:["Flapping detection","Enabled monitors with at least 3 completed failure episodes (transient or recovered incident) in the last 10 minutes."]
 };
 const requested=new URLSearchParams(location.search).get("view");
 const view=Object.hasOwn(views,requested)?requested:"active", flap=view==="flapping", trans=view==="transient";
 const sorting=globalThis.NCMTableSort;
 let sort={key:flap?"episodes":"started",dir:"desc"};
 let offset=0, total=0, filters={}, revision=0, selected=null, cursor=0, detailRevision=0, busy=false, listLoading=false;
 const groupRefs=e=>e.groups?.length?e.groups:[{name:e.group}];
 const groupText=e=>groupRefs(e).map(g=>g.name).join(" · ");
 const groupMatches=(e,name)=>groupRefs(e).some(g=>g.name===name||g.parent_name===name);
 const fields=["search","group","type","from","to","status","ack"];
 $("incident-table").className="incident-table view-"+view;
 $("page-title").textContent=views[view][0];$("description").textContent=views[view][1];
 document.querySelectorAll("[data-view]").forEach(a=>{if(a.dataset.view===view){a.classList.add("active");a.setAttribute("aria-current","page");}});
 $("count-label").textContent=flap?"Flapping monitors":trans?"Matching episodes":"Matching incidents";
 $("ack-metric").hidden=trans||flap;$("pending-metric").hidden=trans||flap;
 $("status-filter").hidden=view!=="history";$("ack-filter").hidden=trans||flap;
 document.querySelectorAll(".event-filter").forEach(n=>n.hidden=flap);
 $("export").hidden=flap;
 function el(tag,text,cls){const n=document.createElement(tag);if(text!==undefined)n.textContent=String(text);if(cls)n.className=cls;return n;}
 function tag(text,cls){return el("span",text,"inc-tag "+cls);}
 function cell(tr,value){const td=el("td");if(value instanceof Node)td.append(value);else td.textContent=String(value??"—");tr.append(td);}
 function fmt(ms){return ms==null?"—":new Date(ms).toLocaleString();}
 function duration(ms){let s=Math.max(0,Math.floor(ms/1000));const d=Math.floor(s/86400);s%=86400;const h=Math.floor(s/3600);s%=3600;const m=Math.floor(s/60);return [d&&d+"d",h&&h+"h",m&&m+"m",s%60+"s"].filter(Boolean).join(" ");}
 function endpoint(e){return e.port? (e.host.includes(":")?"["+e.host+"]":e.host)+":"+e.port:e.host;}
 function state(e){return e.kind==="transient"?"TRANSIENT":e.recovered_at_ms!==null?"RECOVERED":e.closed_at_ms!==null?"CLOSED":"OPEN";}
 function elapsed(e){return (e.recovered_at_ms??e.closed_at_ms??Date.now())-e.started_at_ms;}
 function headline(cols){sorting.header(document,$("head"),cols,sort,key=>{sort=sorting.next(sort,key);offset=0;headline(cols);load(true);});}
 function monitor(e){const d=el("div");d.append(el("strong",e.name),el("small",groupText(e)+" · "+e.type),el("small",endpoint(e)));return d;}
 async function api(path,method="GET",body={}){
  const options={method,credentials:"same-origin",cache:"no-store",headers:{Accept:"application/json"}};
  if(method!=="GET"){options.headers["Content-Type"]="application/json";options.headers["X-NCM-Management"]="1";options.body=JSON.stringify(body);}
  const r=await fetch(path,options);
  if(r.status===401){location.assign("/login");throw new Error("Session expired");}
  const data=await r.json();if(!r.ok)throw new Error(data.error||"Request failed");return data;
 }
 function notice(text,error=false){const n=$("notice");n.hidden=!text;n.className="notice "+(error?"error":"info");n.textContent=text;}
 function query(exporting=false){const p=new URLSearchParams({view,sort:sort.key,dir:sort.dir});Object.entries(filters).forEach(([k,v])=>{if(v!=="")p.set(k,v);});if(!exporting)p.set("offset",offset);return p;}
 function collect(){
  const result={};
  for(const k of fields){if((flap&&["from","to","status","ack"].includes(k))||(view!=="history"&&k==="status")||((flap||trans)&&k==="ack"))continue;
    const v=$(k).value.trim();if(v){result[k]=["from","to"].includes(k)?String(new Date(v).getTime()):v;}
  }
  if(result.from&&result.to&&Number(result.from)>=Number(result.to))throw new Error("From must be before To");
  return result;
 }
 function renderEvents(p){
  total=p.total;$("total").textContent=total;$("ack-count").textContent=p.acknowledged;$("pending-count").textContent=total-p.acknowledged;
  headline(trans?[["ID","id"],["Monitor","name"],["Status","status"],["First failure","started"],["Recovered","ended"],["Duration","duration"],["Failed checks","failures"],["Last failure","reason"]]:[["ID","id"],["Monitor","name"],["Status","status"],["Started","started"],["Ended","ended"],["Duration","duration"],["Acknowledgment","ack"],["Last failure / reason","reason"],["Detail"]]);
  const body=$("rows");body.replaceChildren();
  for(const e of p.rows){
    const tr=el("tr"),s=state(e);cell(tr,"#"+e.id);cell(tr,monitor(e));cell(tr,tag(s,s.toLowerCase()));cell(tr,fmt(e.started_at_ms));cell(tr,fmt(e.recovered_at_ms??e.closed_at_ms));cell(tr,duration(elapsed(e)));
    if(trans){cell(tr,e.failures);cell(tr,e.reason);}
    else{
      const ack=el("div");ack.append(tag(e.acknowledged_at_ms?"ACKNOWLEDGED":"PENDING",e.acknowledged_at_ms?"yes":"no"));if(e.acknowledged_at_ms)ack.append(el("small",e.acknowledged_by+" · "+fmt(e.acknowledged_at_ms)));cell(tr,ack);
      const reason=el("div",e.reason);if(e.closure_reason)reason.append(el("small","Closure: "+e.closure_reason));cell(tr,reason);
      const b=el("button","Detail","btn secondary");b.type="button";b.addEventListener("click",()=>openDetail(e.id));cell(tr,b);
    }
    body.append(tr);
  }
  finish(p.rows.length);
 }
 function renderFlaps(rows){
  rows=rows.filter(e=>(!filters.search||(e.name+" "+e.host).toLowerCase().includes(filters.search.toLowerCase()))&&(!filters.group||groupMatches(e,filters.group))&&(!filters.type||e.type===filters.type));
  total=rows.length;$("total").textContent=total;
  headline([["Monitor ID","id"],["Monitor","name"],["Status"],["Episodes (10 min)","episodes"],["Transient","transients"],["Incidents recovered","incidents"],["Last recovery","recovery"]]);
  rows=sorting.rows(rows,sort,{id:e=>e.monitor_id,name:e=>e.name,episodes:e=>e.episodes,transients:e=>e.transients,incidents:e=>e.incidents,recovery:e=>e.last_recovery_ms},e=>e.monitor_id);
  const body=$("rows");body.replaceChildren();
  const page=rows.slice(offset,offset+50);
  for(const e of page){const tr=el("tr");cell(tr,e.monitor_id);cell(tr,monitor(e));cell(tr,tag("FLAPPING","flapping"));cell(tr,e.episodes);cell(tr,e.transients);cell(tr,e.incidents);cell(tr,fmt(e.last_recovery_ms));body.append(tr);}
  finish(page.length);
 }
 function finish(n){$("empty").hidden=n!==0;$("result").textContent=n?((offset+1)+"–"+(offset+n)+" of "+total):"0 records";$("prev").disabled=offset===0;$("next").disabled=offset+50>=total;$("last-sync").textContent="Synced "+new Date().toLocaleTimeString();notice("");}
 async function load(force=false){
  if(listLoading&&!force)return;
  const rev=++revision;listLoading=true;
  try{
    const result=await api(flap?root+"/flapping":root+"?"+query());
    if(rev!==revision)return;
    const count=flap?result.filter(e=>(!filters.search||(e.name+" "+e.host).toLowerCase().includes(filters.search.toLowerCase()))&&(!filters.group||groupMatches(e,filters.group))&&(!filters.type||e.type===filters.type)).length:result.total;
    if(offset>0&&offset>=count){offset=Math.max(0,Math.floor(Math.max(0,count-1)/50)*50);return load(true);}
    if(flap)renderFlaps(result);else renderEvents(result);
  }catch(e){if(rev===revision){notice("Data may be stale: "+e.message,true);$("last-sync").textContent="Sync failed";}}
  finally{if(rev===revision)listLoading=false;}
 }
 function meta(label,value){const d=el("div");d.append(el("label",label),el("span",value));return d;}
 function renderDetail(d,append=false){
  const e=d.event;$("detail-title").textContent="Incident #"+e.id;$("detail-sub").textContent=e.name+" · "+groupText(e)+" · "+endpoint(e);
  $("detail-meta").replaceChildren(meta("Status",state(e)),meta("Duration",duration(elapsed(e))),meta("First failure",fmt(e.started_at_ms)),meta("Last failure reason",e.reason||"—"),meta("Acknowledgment",e.acknowledged_at_ms?e.acknowledged_by+" · "+fmt(e.acknowledged_at_ms):"Pending"),meta("Ended",fmt(e.recovered_at_ms??e.closed_at_ms)));
  $("acknowledge").hidden=state(e)!=="OPEN"||e.acknowledged_at_ms!==null;
  const timeline=[{t:e.started_at_ms,n:"Incident started (first failed check)"},{t:e.acknowledged_at_ms,n:"Acknowledged by "+e.acknowledged_by},{t:e.recovered_at_ms,n:"Recovery confirmed by monitoring engine"},{t:e.closed_at_ms,n:"Administratively closed: "+e.closure_reason}].filter(x=>x.t!==null).sort((a,b)=>a.t-b.t);
  $("timeline").replaceChildren(...timeline.map(x=>el("li",fmt(x.t)+" — "+x.n)));
  if(!append)$("notes").replaceChildren();
  if(!append&&!d.notes.length)$("notes").append(el("p","No handling notes."));
  for(const n of d.notes){const box=el("div",undefined,"inc-note");box.append(el("strong",n.actor),el("small"," · "+fmt(n.created_at_ms)),el("p",n.note));$("notes").append(box);}
  cursor=d.notes.length?d.notes.at(-1).id:0;$("older").hidden=!d.more;
 }
 async function loadDetail(append=false){
  const id=selected,rev=++detailRevision;
  const d=await api(root+"/"+id+(append?"?before="+cursor:""));
  if(rev===detailRevision&&selected===id&&$("detail").open)renderDetail(d,append);
 }
 async function openDetail(id){
  selected=id;cursor=0;$("detail-title").textContent="Incident #"+id;$("detail-sub").textContent="Loading…";$("detail-meta").replaceChildren();$("notes").replaceChildren();$("timeline").replaceChildren();$("detail-msg").textContent="";$("note").value="";$("acknowledge").hidden=true;$("older").hidden=true;
  $("detail").showModal();
  try{await loadDetail();}catch(e){$("detail-msg").textContent=e.message;}
 }
 async function mutate(path,body){
  if(busy||selected===null)return;busy=true;
  const id=selected;$("detail-msg").textContent="";$("acknowledge").disabled=true;$("note-form").querySelector("button").disabled=true;
  try{await api(root+"/"+id+path,"POST",body);if(selected===id){if(path==="/notes")$("note").value="";await loadDetail();$("detail-msg").textContent="Saved";}await load(true);}
  catch(e){$("detail-msg").textContent=e.message;}
  finally{busy=false;$("acknowledge").disabled=false;$("note-form").querySelector("button").disabled=false;}
 }
 $("acknowledge").addEventListener("click",()=>mutate("/ack",{}));$("note-form").addEventListener("submit",e=>{e.preventDefault();mutate("/notes",{note:$("note").value});});
 $("older").addEventListener("click",async()=>{try{await loadDetail(true);}catch(e){$("detail-msg").textContent=e.message;}});
 $("close-detail").addEventListener("click",()=>$("detail").close());$("detail").addEventListener("close",()=>{selected=null;++detailRevision;});
 $("apply").addEventListener("click",()=>{try{filters=collect();offset=0;load(true);}catch(e){notice(e.message,true);}});
 $("reset").addEventListener("click",()=>{fields.forEach(k=>$(k).value="");filters={};offset=0;load(true);});
 $("refresh").addEventListener("click",()=>load(true));$("prev").addEventListener("click",()=>{offset=Math.max(0,offset-50);load(true);});$("next").addEventListener("click",()=>{if(offset+50<total){offset+=50;load(true);}});
 $("export").addEventListener("click",async()=>{const b=$("export");b.disabled=true;try{
   const r=await fetch(root+"/export?"+query(true),{credentials:"same-origin",cache:"no-store"});
   if(r.status===401){location.assign("/login");return;}if(!r.ok){const d=await r.json();throw new Error(d.error||"Export failed");}
   const url=URL.createObjectURL(await r.blob()),a=el("a");a.href=url;a.download="ncm-"+view+".csv";document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
 }catch(e){notice(e.message,true);}finally{b.disabled=false;}});
 load();setInterval(()=>{if(!$("detail").open&&!listLoading)load();},5000);
})();
