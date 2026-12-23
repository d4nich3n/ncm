"use strict";
(() => {
  const collator = new Intl.Collator(undefined, {numeric:true, sensitivity:"base"});
  const headers = new WeakMap();
  function compare(a,b,dir="asc") {
    const missing=v=>v==null||(typeof v==="number"&&!Number.isFinite(v))||v==="";
    if(missing(a)||missing(b))return missing(a)===missing(b)?0:missing(a)?1:-1;
    const c=typeof a==="number"&&typeof b==="number"?a-b:collator.compare(String(a),String(b));
    return dir==="desc"?-c:c;
  }
  function rows(records,sort,values,id=r=>r.id) {
    const value=values[sort.key];
    return value?[...records].sort((a,b)=>compare(value(a),value(b),sort.dir)||compare(id(a),id(b),"asc")):[...records];
  }
  function next(sort,key) {return {key,dir:sort.key===key&&sort.dir==="asc"?"desc":"asc"};}
  // Preserve DOM and keyboard focus during periodic refreshes.
  function header(doc,head,columns,sort,onSort) {
    let entry=headers.get(head);
    const signature=JSON.stringify(columns);
    if(!entry||entry.signature!==signature){
      const tr=doc.createElement("tr"),items=[];
      for(const [label,key,cls] of columns){
        const th=doc.createElement("th");th.scope="col";if(cls)th.className=cls;
        if(key){
          const b=doc.createElement("button");b.type="button";b.className="sort-button";
          const title=doc.createElement("span");title.textContent=label;
          const arrow=doc.createElement("span");arrow.className="sort-arrow";arrow.setAttribute("aria-hidden","true");
          b.append(title,arrow);b.addEventListener("click",()=>entry.onSort(key));th.append(b);
          items.push({th,b,arrow,key,label});
        }else{th.textContent=label;}
        tr.append(th);
      }
      entry={signature,items,onSort};headers.set(head,entry);head.replaceChildren(tr);
    }
    entry.onSort=onSort;
    for(const {th,b,arrow,key,label} of entry.items){
      const active=sort.key===key;
      th.setAttribute("aria-sort",active?(sort.dir==="asc"?"ascending":"descending"):"none");
      arrow.textContent=active?(sort.dir==="asc"?"↑":"↓"):"↕";
      b.setAttribute("aria-label",label+": sort "+(active&&sort.dir==="asc"?"descending":"ascending"));
    }
  }
  const api={compare,rows,next,header};
  if(typeof module==="object"&&module.exports)module.exports=api;
  else globalThis.NCMTableSort=api;
})();
