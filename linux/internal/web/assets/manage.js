"use strict";
(()=>{
  const $=id=>document.getElementById(id);
  const model=window.NCMFormModel,sorting=globalThis.NCMTableSort;
  const isGroups=window.location.pathname==="/manage/groups";
  const state={monitors:[],groups:[],sounds:[],loaded:false,page:1,sort:{key:"name",dir:"asc"},editor:null,groupEditor:null,baseOptions:{},protocolType:"",fields:new Map(),confirmAction:null,busy:false};
  const e=(tag,cls="",value)=>{const n=document.createElement(tag);if(cls)n.className=cls;if(value!==undefined)n.textContent=String(value);return n;};
  const text=(id,v)=>{$(id).textContent=String(v);};
  const notice=(id,message,tone="info")=>{const n=$(id);n.hidden=!message;n.className="notice "+tone;n.textContent=message||"";};
  const api=async(path,method="GET",body)=>{
    const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),22000);
    try{
      const init={method,cache:"no-store",credentials:"same-origin",signal:controller.signal,headers:{Accept:"application/json"}};
      if(method!=="GET"){init.headers["Content-Type"]="application/json";init.headers["X-NCM-Management"]="1";init.body=JSON.stringify(body??{});}
      const r=await fetch(path,init);
      if(r.status===401&&document.body?.dataset?.authenticated)window.location.assign("/login");
      let result;try{result=await r.json();}catch{result={error:"Unexpected server response"};}
      if(!r.ok){const error=new Error(result.error||"Request failed");error.status=r.status;error.saved=result.saved;throw error;}
      return result;
    }catch(err){
      if(err.name==="AbortError")throw new Error("Request timeout. Refresh the management list before retrying.");
      throw err;
    }finally{clearTimeout(timer);}
  };
  function fillOptions(select,values,initial=""){
    select.replaceChildren();
    for(const [value,label] of values){const option=e("option","",label);option.value=String(value);select.append(option);}
    select.value=String(initial);
  }
  function groupRefs(m){return m.groups?.length?m.groups:[{name:m.group_name||"Default"}];}
  function groupLabel(m){return groupRefs(m).map(g=>g.name).join(" · ");}
  function groupMatch(m,name){return groupRefs(m).some(g=>g.name===name||g.parent_name===name);}
  function statusOf(m){return m.archived_at_ms!=null?"archived":m.enabled?"enabled":"disabled";}
  function addr(m){return m.port?((m.host.includes(":")?"["+m.host+"]":m.host)+":"+m.port):m.host;}
  function action(label,fn,cls="secondary",disabled=false){
    const b=e("button","btn "+cls,label);b.type="button";b.disabled=disabled;b.addEventListener("click",fn);return b;
  }
  function cell(row,value,cls=""){const td=e("td",cls);if(value instanceof Node)td.append(value);else td.textContent=String(value);row.append(td);return td;}
  function thRow(columns){
    sorting.header(document,$("manage-head"),columns,state.sort,key=>{state.sort=sorting.next(state.sort,key);state.page=1;render();});
  }
  function setAvailable(ok){
    state.loaded=ok;$("management-panel").hidden=!ok;$("manage-summary").hidden=!ok||isGroups;
    $("add-record").disabled=!ok;$("reload-engine").disabled=!ok;
    $("manage-dot").className="dot "+(ok?"up":"down");text("manage-state",ok?"Management available":"Management unavailable");
  }
  async function load(message="",tone="info",preserve=true){
    try{
      const [monitors,groups,sounds]=await Promise.all([api("/api/admin/monitors"),api("/api/admin/groups"),document.body?.dataset?.authenticated?api("/api/sounds"):Promise.resolve([{id:1,key:"default",name:"Default"},{id:2,key:"none",name:"No sound"}])]);
      if(!Array.isArray(monitors)||!Array.isArray(groups))throw new Error("Invalid configuration response");
      state.monitors=monitors;state.groups=groups;state.sounds=sounds;setAvailable(true);
      const previous=preserve?$("manage-group").value:"";
      fillOptions($("manage-group"),[["","All groups"],...groups.map(g=>[g.name,g.name])],groups.some(g=>g.name===previous)?previous:"");
      notice("manage-notice",message,tone);render();
    }catch(err){
      setAvailable(false);
      const unauthorized=err.status===403;
      text("access-label",unauthorized?"Access denied":"Management API unavailable");
      notice("manage-notice",unauthorized?
        (document.body?.dataset?.authenticated?"Administrator access required. Sign in with an administrator account.":"Management requires a loopback connection. Use an SSH local-port tunnel from your admin PC."):
        err.message,"error");
    }
  }
  function counts(records){
    const enabled=records.filter(m=>statusOf(m)==="enabled").length;
    const disabled=records.filter(m=>statusOf(m)==="disabled").length;
    text("configured-count",records.length);text("enabled-count",enabled);text("disabled-count",disabled);
    text("archived-count",records.length-enabled-disabled);
  }
  function render(){
    const q=$("manage-search").value.trim().toLowerCase(),group=$("manage-group").value,status=$("manage-status").value;
    let records;
    if(isGroups){
      records=state.groups.filter(g=>!q||g.name.toLowerCase().includes(q));
      records=sorting.rows(records,state.sort,{name:g=>g.name,enabled:g=>g.enabled_count,disabled:g=>g.disabled_count,archived:g=>g.archived_count});
      thRow([["Group name","name"],["Enabled","enabled"],["Disabled","disabled"],["Archived","archived"],["Actions"]]);
      $("management-panel").querySelector("table").classList.add("groups-table");
    }else{
      records=state.monitors.filter(m=>{
        const s=statusOf(m);
        if(group&&!groupMatch(m,group))return false;
        if(status==="current"&&s==="archived")return false;
        if(status!=="current"&&status!=="all"&&s!==status)return false;
        return !q||[m.name,m.host,groupLabel(m),model.types[m.type],m.port].some(v=>String(v??"").toLowerCase().includes(q));
      });
      counts(records);
      records=sorting.rows(records,state.sort,{name:m=>m.name,type:m=>model.types[m.type]||m.type,target:addr,status:statusOf,schedule:m=>m.interval_seconds});
      thRow([["Monitor / group","name"],["Type","type"],["Target","target"],["Status","status"],["Schedule","schedule"],["Actions"]]);
    }
    const size=25,pages=Math.max(1,Math.ceil(records.length/size));
    state.page=Math.min(Math.max(1,state.page),pages);
    const first=(state.page-1)*size,last=Math.min(first+size,records.length);
    const fragment=document.createDocumentFragment();
    for(const record of records.slice(first,last))fragment.append(isGroups?groupRow(record):monitorRow(record));
    $("manage-rows").replaceChildren(fragment);
    $("manage-empty").hidden=records.length>0;
    text("manage-empty",isGroups?"No groups match your search.":"No monitors match the selected filters.");
    text("manage-result-count",records.length?`Showing ${first+1}–${last} of ${records.length}`:"Showing 0 records");
    text("manage-page",state.page+" / "+pages);
    $("manage-prev").disabled=state.page<=1;$("manage-next").disabled=state.page>=pages;
  }
  function monitorRow(m){
    const s=statusOf(m),row=e("tr",s==="archived"?"row-archived":"");
    const name=e("div");name.append(e("div","monitor-name",m.name),e("span","monitor-group",groupLabel(m)),e("span","monitor-group","Sound: "+(state.sounds.find(s=>s.key===m.sound_name)?.name||m.sound_name||"Default")));
    cell(row,name,"m-name");cell(row,e("span","type-tag",model.types[m.type]||m.type));
    cell(row,e("span","target",addr(m)),"m-target");
    const label=e("span","config-pill config-"+s,s[0].toUpperCase()+s.slice(1));
    cell(row,label,"m-status");
    const schedule=e("div");schedule.append(e("div","",m.interval_seconds+" sec interval"),e("span","monitor-group",m.timeout_seconds+" sec timeout"));
    cell(row,schedule,"m-schedule");
    const actions=e("div","row-actions");
    if(s==="archived"){
      actions.append(action("Restore",()=>confirm("Restore monitor","Restore "+m.name+" as disabled? You can enable it after reviewing the configuration.",()=>api("/api/admin/monitors/"+m.id+"/restore","POST"),"Monitor restored as disabled.")));
    }else{
      actions.append(action("Edit",()=>openMonitor(m)));
      actions.append(action(m.enabled?"Disable":"Enable",()=>{
        const enabled=!m.enabled;
        confirm(enabled?"Enable monitor":"Disable monitor",enabled?
          "Start scheduled checks for "+m.name+"?":
          "Stop checks for "+m.name+"? An open incident will be closed administratively, not as recovery.",
          ()=>api("/api/admin/monitors/"+m.id+"/enabled","POST",{enabled}),enabled?"Monitor enabled.":"Monitor disabled.");
      }));
      actions.append(action("Archive",()=>confirm("Archive monitor","Archive "+m.name+"? Monitoring stops and all incident history is retained. You can restore it later.",()=>api("/api/admin/monitors/"+m.id,"DELETE"),"Monitor archived.","secondary"),"secondary"));
    }
    if(document.body?.dataset?.authenticated)actions.append(action("Delete",()=>confirm("Delete monitor permanently","Permanently delete "+m.name+"? Monitoring stops, configuration cannot be restored, and completed incident history is kept until its retention expires.",()=>api("/api/admin/monitors/"+m.id+"/permanent","DELETE"),"Monitor deleted permanently.","danger"),"danger"));
    cell(row,actions,"m-actions");
    return row;
  }
  function groupRow(g){
    const row=e("tr"),total=g.enabled_count+g.disabled_count+g.archived_count;
    cell(row,e("div","monitor-name",g.name),"group-name");
    cell(row,g.enabled_count);cell(row,g.disabled_count);cell(row,g.archived_count);
    const actions=e("div","row-actions");
    const reserved=g.name==="Default",hasChildren=state.groups.some(c=>c.parent_id===g.id);
    actions.append(action("Rename",()=>openGroup(g),"secondary",reserved));
    const remove=action("Delete",()=>confirm("Delete group","Delete empty group "+g.name+"?",()=>api("/api/admin/groups/"+g.id,"DELETE"),"Group deleted.","danger"),"danger",reserved||total>0||hasChildren);
    if(reserved||total>0||hasChildren)remove.title=reserved?"Default group is reserved":"Remove child groups and reassign monitors before deleting";
    actions.append(remove);cell(row,actions,"m-actions");
    return row;
  }
  function configControls(type,base){
    const container=$("protocol-fields");container.replaceChildren();state.fields=new Map();
    const defs=model.fields(type);
    $("protocol-section").hidden=defs.length===0;
    text("protocol-hint",type==="mqtt"?"MQTT 3.1.1, dedicated random topic and non-retained message.":type==="tcp_request"?"Choose the frame boundary used by your application protocol.":"Protocol-specific settings.");
    for(const f of defs){
      const label=e("label","editor-field"+(f.wide?" wide":""));
      let control;
      if(f.kind==="checkbox"){
        label.className="editor-field";
        const check=e("span","check-label");control=e("input");control.type="checkbox";control.checked=model.display(f,base[f.key]);check.append(control,e("span","",f.label));label.append(check);
      }else{
        label.append(e("span","",f.label));
        if(f.kind==="select"){
          control=e("select");fillOptions(control,f.values,model.display(f,base[f.key]));
        }else if(f.kind==="textarea"||f.kind==="json"){
          control=e("textarea");control.rows=f.kind==="json"?3:3;control.value=model.display(f,base[f.key]);
        }else{
          control=e("input");control.type=f.kind==="number"?"number":"text";control.value=model.display(f,base[f.key]);
          if(f.kind==="number"){control.min=f.min;control.max=f.max;}
        }
        label.append(control);
      }
      control.dataset.optionKey=f.key;
      if(f.help)label.append(e("small","",f.help));
      container.append(label);state.fields.set(f.key,control);
    }
    $("payload-warning").hidden=!["tcp_request","udp_request","http_request","mqtt"].includes(type);
  }
  function setType(type,reset){
    if(reset){state.baseOptions={};$("m-port").value=model.defaultPort(type)||"";}
    state.protocolType=type;
    const noPort=model.noPort(type);
    $("port-field").hidden=noPort;$("m-port").required=!noPort;
    $("m-host").parentElement.classList.toggle("wide",noPort);
    text("host-label",type.startsWith("http")?"Target URL":type==="dns"?"DNS resolver IP / hostname":"IP address / hostname");
    $("m-host").placeholder=type.startsWith("http")?"https://app.internal/health":type==="dns"?"192.0.2.53":"192.0.2.103";
    configControls(type,state.baseOptions);
  }
  function openMonitor(m=null){
    state.editor=m;state.baseOptions={};
    try{state.baseOptions=m?model.options(m.options_json):{};}catch(err){notice("manage-notice",err.message,"error");return;}
    text("monitor-editor-title",m?"Edit monitor":"Add monitor");
    $("monitor-form").reset();
    $("m-name").value=m?.name||"";
    const assigned=new Set(groupRefs(m||{group_name:"Default"}).map(g=>g.name));
    const groupBox=$("m-group");groupBox.replaceChildren();
    for(const g of state.groups){
      const label=e("label",g.parent_id?"child-group":"");
      const check=e("input");check.type="checkbox";check.value=String(g.id);check.checked=assigned.has(g.name);
      label.append(check,e("span","",g.name));groupBox.append(label);
    }
    fillOptions($("m-type"),Object.entries(model.types),m?.type||"tcp");
    $("m-host").value=m?.host||"";
    $("m-port").value=m?.port||"";
    $("m-interval").value=m?.interval_seconds||5;
    $("m-timeout").value=m?.timeout_seconds||2;
    $("m-failure").value=m?.failure_threshold||3;
    $("m-recovery").value=m?.recovery_threshold||2;
    $("m-enabled").checked=m?m.enabled:true;
    const soundKey=m?.sound_name||"default";
    fillOptions($("m-sound"),state.sounds.map(s=>[s.key,s.name]),soundKey);
    $("m-sound-preview").disabled=soundKey==="none";text("m-sound-result","");
    notice("monitor-form-message","");
    setType($("m-type").value,false);
    $("monitor-editor").showModal();
  }
  function formPayload(){
    const type=$("m-type").value,values={};
    for(const [key,control] of state.fields)values[key]=control.type==="checkbox"?control.checked:control.value;
    const opts=model.serialize(type,state.baseOptions,values);
    const selected=[...$("m-group").querySelectorAll("input:checked")].map(x=>Number(x.value));
    if(!selected.length)throw new Error("Select at least one group.");
    return {name:$("m-name").value.trim(),group_ids:selected,type,
      host:$("m-host").value.trim(),port:model.noPort(type)?0:Number($("m-port").value),
      interval_seconds:Number($("m-interval").value),timeout_seconds:Number($("m-timeout").value),
      failure_threshold:Number($("m-failure").value),recovery_threshold:Number($("m-recovery").value),
      enabled:$("m-enabled").checked,sound_name:$("m-sound").value||"default",options_json:JSON.stringify(opts)};
  }
  function openGroup(g=null){
    state.groupEditor=g;text("group-editor-title",g?"Rename group":"Add group");$("g-name").value=g?.label||g?.name||"";
    fillOptions($("g-parent"),[["","None (root group)"],...state.groups.filter(p=>!p.parent_id&&p.name!=="Default").map(p=>[p.id,p.name])],g?.parent_id||"");
    $("g-parent").disabled=Boolean(g);
    notice("group-form-message","");$("group-editor").showModal();
  }
  function busy(value){
    state.busy=value;
    for(const id of ["save-monitor","test-monitor","save-group","confirm-action"])$(id).disabled=value;
    for(const b of document.querySelectorAll("[data-close]"))b.disabled=value;
  }
  function confirm(title,message,fn,success,cls="primary"){
    state.confirmAction={fn,success};text("confirm-title",title);text("confirm-text",message);notice("confirm-error","");
    const button=$("confirm-action");button.className="btn "+cls;button.textContent="Confirm";
    $("confirm-dialog").showModal();
  }
  async function completeMutation(promise,dialogID,message,messageID){
    busy(true);notice(messageID,"");
    try{await promise();$(dialogID).close();await load(message);}
    catch(err){
      if(err.saved===true){$(dialogID).close();await load(err.message,"warning");}
      else notice(messageID,err.message,"error");
    }finally{busy(false);}
  }

  $("m-type").addEventListener("change",()=>setType($("m-type").value,true));
  let monitorPreview=null,monitorPreviewTimer=null;
  function stopMonitorPreview(){clearTimeout(monitorPreviewTimer);if(monitorPreview){monitorPreview.pause();monitorPreview=null;}}
  $("m-sound").addEventListener("change",()=>{stopMonitorPreview();$("m-sound-preview").disabled=$("m-sound").value==="none";text("m-sound-result","");});
  $("monitor-editor").addEventListener("close",stopMonitorPreview);
  $("m-sound-preview").addEventListener("click",async()=>{
    stopMonitorPreview();const sound=state.sounds.find(s=>s.key===$("m-sound").value);
    if(!sound||sound.key==="none")return;
    const audio=new Audio("/api/sounds/"+sound.id+"/audio?v="+(sound.updated_at_ms||0));
    monitorPreview=audio;audio.volume=0.5;
    try{await audio.play();if(monitorPreview!==audio){audio.pause();return;}text("m-sound-result","Playing "+sound.name);monitorPreviewTimer=setTimeout(stopMonitorPreview,15000);}
    catch(err){if(monitorPreview===audio){text("m-sound-result","Unable to play: "+err.message);stopMonitorPreview();}}
    audio.addEventListener("ended",()=>{if(monitorPreview===audio){text("m-sound-result","Preview finished");stopMonitorPreview();}});
  });
  $("monitor-form").addEventListener("submit",event=>{
    event.preventDefault();if(state.busy)return;
    let payload;try{payload=formPayload();}catch(err){notice("monitor-form-message",err.message,"error");return;}
    const old=state.editor;
    completeMutation(()=>api("/api/admin/monitors"+(old?"/"+old.id:""),old?"PUT":"POST",payload),"monitor-editor",old?"Monitor updated.":"Monitor created.","monitor-form-message");
  });
  $("test-monitor").addEventListener("click",async()=>{
    if(state.busy||!$("monitor-form").reportValidity())return;
    let payload;try{payload=formPayload();}catch(err){notice("monitor-form-message",err.message,"error");return;}
    if(["tcp_request","udp_request","http_request","mqtt"].includes(payload.type)&&!window.confirm("Send one test request to the configured target? Use only safe, non-transactional test payloads."))return;
    busy(true);notice("monitor-form-message","Running one connection test…");
    try{
      const r=await api("/api/admin/test","POST",payload);
      notice("monitor-form-message",(r.ok?"PASS: ":"FAIL: ")+r.message+" · "+(r.elapsed_ms===0?"<1":r.elapsed_ms)+" ms (test timeout "+r.timeout_seconds+" sec)",r.ok?"info":"error");
    }catch(err){notice("monitor-form-message",err.message,"error");}
    finally{busy(false);}
  });
  $("group-form").addEventListener("submit",event=>{
    event.preventDefault();if(state.busy)return;
    const g=state.groupEditor;
    completeMutation(()=>api("/api/admin/groups"+(g?"/"+g.id:""),g?"PUT":"POST",{name:$("g-name").value.trim(),parent_id:$("g-parent").value?Number($("g-parent").value):null}),"group-editor",g?"Group renamed.":"Group created.","group-form-message");
  });
  $("confirm-action").addEventListener("click",()=>{
    if(state.busy||!state.confirmAction)return;
    const {fn,success}=state.confirmAction;
    completeMutation(fn,"confirm-dialog",success,"confirm-error");
  });
  for(const b of document.querySelectorAll("[data-close]"))b.addEventListener("click",()=>{if(!state.busy)$(b.dataset.close).close();});
  for(const id of ["monitor-editor","group-editor","confirm-dialog"])$(id).addEventListener("cancel",event=>{if(state.busy)event.preventDefault();});
  $("add-record").addEventListener("click",()=>{if(state.loaded)(isGroups?openGroup():openMonitor());});
  $("refresh-list").addEventListener("click",()=>load());
  $("reload-engine").addEventListener("click",async()=>{
    $("reload-engine").disabled=true;
    try{await api("/api/admin/reload","POST");await load("Engine configuration synchronized.");}
    catch(err){notice("manage-notice",err.message,"error");}
    finally{$("reload-engine").disabled=!state.loaded;}
  });
  for(const id of ["manage-search","manage-group","manage-status"])$(id).addEventListener(id==="manage-search"?"input":"change",()=>{state.page=1;render();});
  $("manage-reset").addEventListener("click",()=>{$("manage-search").value="";$("manage-group").value="";$("manage-status").value="current";state.page=1;render();});
  $("manage-prev").addEventListener("click",()=>{state.page--;render();});
  $("manage-next").addEventListener("click",()=>{state.page++;render();});
  if(isGroups){
    $("groups-nav").classList.add("active");$("groups-nav").setAttribute("aria-current","page");
    text("section-title","Groups");text("page-title","Monitor groups");text("page-description","Organize connectivity checks by service, environment or location.");
    text("table-title","Groups");text("table-subtitle","Rename groups or delete empty groups.");
    text("add-record","+ Add group");document.querySelector(".admin-filters").classList.add("groups-view");
    for(const el of document.querySelectorAll(".monitor-filter"))el.hidden=true;
  }else{
    $("monitors-nav").classList.add("active");$("monitors-nav").setAttribute("aria-current","page");
    text("section-title","Monitors");text("page-title","Monitor management");text("page-description","Create and configure connectivity checks. Changes apply to the engine without restarting NCM.");
    text("table-title","Monitors");text("table-subtitle","Enabled, disabled and archived connectivity checks.");
    text("add-record","+ Add monitor");
  }
  load();
})();
