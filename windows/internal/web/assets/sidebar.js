"use strict";
(()=>{
  const app=document.querySelector(".app"), toggle=document.querySelector(".sidebar-toggle");
  if(!app||!toggle)return;
  const storageKey="ncm.sidebar.collapsed", mobile=window.matchMedia("(max-width:760px)");
  let collapsed=false;
  try{collapsed=localStorage.getItem(storageKey)==="true";}catch(_){}
  function apply(){
    app.classList.toggle("is-sidebar-collapsed",collapsed);
    const label=mobile.matches?(collapsed?"Open navigation":"Hide navigation"):(collapsed?"Expand sidebar":"Collapse sidebar");
    toggle.title=label;
    toggle.setAttribute("aria-label",label);
    toggle.setAttribute("aria-expanded",String(!collapsed));
  }
  toggle.addEventListener("click",()=>{
    collapsed=!collapsed;
    try{localStorage.setItem(storageKey,String(collapsed));}catch(_){}
    apply();
  });
  mobile.addEventListener("change",apply);
  apply();
})();
