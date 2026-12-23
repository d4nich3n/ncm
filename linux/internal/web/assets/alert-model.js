"use strict";
(function(factory){
 const model=factory();if(typeof module==="object"&&module.exports)module.exports=model;else window.NCMAlertQueue=model;
})(function(){
 class AlertQueue{
  constructor(repeatMS=30000){this.repeatMS=repeatMS;this.items=new Map();this.last=new Map();}
  replace(rows){
   const next=new Map();
   for(const r of rows){if(!r||!Number.isSafeInteger(r.incident_id)||!Number.isSafeInteger(r.sound_id)||r.incident_id<1||r.sound_id<1)continue;next.set(r.incident_id,r);}
   for(const [id,old] of this.items){const item=next.get(id);if(!item||item.sound_id!==old.sound_id||item.sound_updated_at_ms!==old.sound_updated_at_ms)this.last.delete(id);}
   this.items=next;
  }
  clear(){this.items.clear();this.last.clear();}
  get count(){return this.items.size;}
  contains(row){const r=this.items.get(row.incident_id);return !!r&&r.sound_id===row.sound_id&&r.sound_updated_at_ms===row.sound_updated_at_ms;}
  next(now){
   let best=null,score=Infinity;
   for(const r of this.items.values()){
    const last=this.last.get(r.incident_id)??-Infinity;
    if(now-last<this.repeatMS)continue;
    if(best===null||last<score||(last===score&&r.incident_id<best.incident_id)){best=r;score=last;}
   }
   return best;
  }
  mark(row,now){if(this.contains(row))this.last.set(row.incident_id,now);}
 }
 return AlertQueue;
});
