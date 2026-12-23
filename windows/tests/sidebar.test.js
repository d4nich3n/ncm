"use strict";
const assert=require("node:assert/strict"), fs=require("node:fs"), path=require("node:path"), vm=require("node:vm");
const root=path.join(__dirname,"../internal/web/assets");
const code=fs.readFileSync(path.join(root,"sidebar.js"),"utf8");
const menus=["Dashboard","Active problems","Active incidents","Incident history","Transient failures","Flapping","Monitors","Groups","Sounds","Users","Audit log","My account","Sign out","System health","Status API"];
for(const file of ["index.html","manage.html","auth.html","incidents.html","sounds.html"]){
  const html=fs.readFileSync(path.join(root,file),"utf8");
  assert.match(html,/rel="icon" type="image\/svg\+xml" href="\/assets\/ncm-icon\.svg/);
  assert.match(html,/\/assets\/sidebar\.css/);
  assert.match(html,/\/assets\/sidebar\.js/);
  for(const menu of menus){
    assert.ok(html.includes('aria-label="'+menu+'"><svg class="menu-icon"'),file+" missing icon: "+menu);
  }
}
const data={};
function prepare(mobile=false){
 let collapsed=false, resize, click;
 const media={matches:mobile,addEventListener:(name,cb)=>{assert.equal(name,"change");resize=cb}};
 const toggle={attrs:{},setAttribute(k,v){this.attrs[k]=v},addEventListener(name,cb){assert.equal(name,"click");click=cb}};
 const app={classList:{toggle(name,value){assert.equal(name,"is-sidebar-collapsed");collapsed=value}}};
 vm.runInNewContext(code,{document:{querySelector:k=>k===".app"?app:toggle},window:{matchMedia:()=>media},localStorage:{getItem:k=>data[k],setItem:(k,v)=>data[k]=v}});
 return {toggle,get collapsed(){return collapsed},click,resize,media};
}
let ui=prepare();
assert.equal(ui.collapsed,false);
assert.equal(ui.toggle.attrs["aria-label"],"Collapse sidebar");
ui.click();
assert.equal(ui.collapsed,true);
assert.equal(ui.toggle.attrs["aria-expanded"],"false");
ui=prepare();
assert.equal(ui.collapsed,true,"preference not retained");
ui.click();
assert.equal(ui.collapsed,false);
ui.media.matches=true;ui.resize();
assert.equal(ui.toggle.attrs["aria-label"],"Hide navigation");
ui.click();
assert.equal(ui.toggle.attrs["aria-label"],"Open navigation");
assert.equal(ui.collapsed,true);
console.log("Sidebar: all menu icons, favicon, compact navigation, persisted preference and mobile controls — PASS");
