"use strict";
(()=>{
  const $=id=>document.getElementById(id);
  async function api(path,method="GET",body={},login=false){
    const options={method,credentials:"same-origin",cache:"no-store",headers:{Accept:"application/json"}};
    if(method!=="GET"){options.headers["Content-Type"]="application/json";options.headers["X-NCM-Management"]="1";options.body=JSON.stringify(body);}
    const r=await fetch(path,options);
    if(r.status===401&&!login){location.assign("/login");throw new Error("Session expired");}
    const data=await r.json();if(!r.ok)throw new Error(data.error||"Request failed");return data;
  }
  const message=(text,id="auth-message")=>{const n=$(id);if(n)n.textContent=text||"";};
  async function submit(form,work,msg="auth-message"){
    const b=form.querySelector('button[type="submit"]');if(b.disabled)return;
    b.disabled=true;message("",msg);try{await work();}catch(e){message(e.message,msg);}finally{b.disabled=false;}
  }
  document.querySelectorAll("[data-logout]").forEach(b=>b.addEventListener("click",async()=>{
    b.disabled=true;try{await api("/api/auth/logout","POST");location.assign("/login");}catch(e){alert(e.message);b.disabled=false;}
  }));
  const page=document.body.dataset.page;
  if(page==="login"){
    const form=$("login-form");form.addEventListener("submit",e=>{e.preventDefault();submit(form,async()=>{
      const password=$("login-password").value;$("login-password").value="";
      await api("/api/auth/login","POST",{username:$("login-name").value,password},true);location.assign("/");
    });});return;
  }
  if(page==="account"){
    const form=$("password-form");form.addEventListener("submit",e=>{e.preventDefault();submit(form,async()=>{
      const password=$("new-password").value;if(password!==$("confirm-password").value)throw new Error("Passwords do not match");
      await api("/api/auth/password","POST",{current_password:$("current-password").value,password});form.reset();location.assign("/login");
    });});return;
  }
  const row=(table,values)=>{const tr=document.createElement("tr");for(const v of values){const td=document.createElement("td");if(v instanceof Node)td.append(v);else td.textContent=String(v);tr.append(td);}table.append(tr);};
  const stamp=ms=>new Date(ms).toLocaleString();
  if(page==="users"){
    let selected=null,list=[],sort={key:"name",dir:"asc"};const sorting=globalThis.NCMTableSort;
    const editor=$("user-editor"),form=$("user-form");
    const open=u=>{
      selected=u;$("editor-title").textContent=u?"Edit user":"Add user";$("edit-name").value=u?u.username:"";$("edit-name").disabled=!!u;
      $("edit-role").value=u?u.role:"operator";$("edit-enabled").checked=u?u.enabled:true;$("edit-enabled").disabled=!u;
      $("edit-password").value="";$("edit-password").required=!u;message("","editor-message");editor.showModal();
    };
    function render(){
      sorting.header(document,$("users-head"),[["Username","name"],["Role","role"],["Status","status"],["Created","created"],["Actions"]],sort,key=>{sort=sorting.next(sort,key);render();});
      const table=$("user-rows");table.replaceChildren();
      for(const u of sorting.rows(list,sort,{name:u=>u.username,role:u=>u.role,status:u=>u.enabled?"Enabled":"Disabled",created:u=>u.created_at_ms})){
        const b=document.createElement("button");b.type="button";b.className="btn secondary";b.textContent="Edit";b.addEventListener("click",()=>open(u));
        const actions=document.createElement("div");actions.className="user-row-actions";actions.append(b);
        const del=document.createElement("button");del.type="button";del.className="btn danger";del.textContent="Delete";
        const self=String(document.body.dataset.user||"").toLowerCase()===u.username.toLowerCase();
        const lastAdmin=u.role==="admin"&&u.enabled&&list.filter(v=>v.role==="admin"&&v.enabled).length<=1;
        del.disabled=self||lastAdmin;
        if(self||lastAdmin)del.title=self?"Cannot delete your own account":"At least one enabled administrator is required";
        del.addEventListener("click",async()=>{
          if(del.disabled||!window.confirm("Permanently delete user "+u.username+"? Existing sessions will be revoked."))return;
          del.disabled=true;
          try{await api("/api/admin/users/"+u.id,"DELETE");if(await load())message("User deleted.");}
          catch(e){message(e.message);del.disabled=false;}
        });
        actions.append(del);
        row(table,[u.username,u.role,u.enabled?"Enabled":"Disabled",stamp(u.created_at_ms),actions]);
      }
    }
    async function load(){
      try{list=await api("/api/admin/users");render();return true;}catch(e){message(e.message);return false;}
    }
    $("add-user").addEventListener("click",()=>open(null));$("close-editor").addEventListener("click",()=>editor.close());
    editor.addEventListener("close",()=>{$("edit-password").value="";});
    form.addEventListener("submit",e=>{e.preventDefault();submit(form,async()=>{
      const role=$("edit-role").value,password=$("edit-password").value;
      if(selected)await api("/api/admin/users/"+selected.id,"PUT",{role,enabled:$("edit-enabled").checked,password});
      else await api("/api/admin/users","POST",{username:$("edit-name").value,role,password});
      editor.close();await load();message("User saved.");
    },"editor-message");});load();return;
  }
  if(page==="audit"){
    const sorting=globalThis.NCMTableSort,more=$("audit-more"),columns=[["Time","time"],["Actor","actor"],["Action","action"],["Target","target"],["Outcome","outcome"],["Source IP","ip"]];
    let sort={key:"time",dir:"desc"},offset=0,anchor=0,revision=0;
    function header(){sorting.header(document,$("audit-head"),columns,sort,key=>{sort=sorting.next(sort,key);header();load(true);});}
    async function load(reset){
      const rev=++revision;more.disabled=true;
      try{
        if(reset){offset=0;anchor=0;$("audit-rows").replaceChildren();}
        const params=new URLSearchParams({sort:sort.key,dir:sort.dir,offset,anchor});
        const page=await api("/api/admin/audit/page?"+params);
        if(rev!==revision)return;
        const table=$("audit-rows");
        for(const v of page.rows)row(table,[stamp(v.timestamp_ms),v.actor,v.action,v.target,v.outcome,v.remote_ip]);
        anchor=page.anchor;offset+=page.rows.length;more.disabled=!page.more;
        message(offset?"":"No audit events.");
      }catch(e){if(rev===revision){message(e.message);more.disabled=false;}}
    }
    $("audit-refresh").addEventListener("click",()=>load(true));more.addEventListener("click",()=>load(false));header();load(true);
  }
})();
