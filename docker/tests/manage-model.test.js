"use strict";
const assert=require("node:assert/strict");
const model=require("../internal/web/assets/manage-model.js");
function form(type,base,changes={}){
  const fields=model.fields(type), values={};
  for(const f of fields)values[f.key]=model.display(f,base[f.key]);
  return model.serialize(type,base,{...values,...changes});
}
const ascii={payload:"PING",send_terminator:"crlf",expected:"PING",match:"exact",response_mode:"delimiter",response_delimiter:"\r\n"};
assert.deepEqual(form("tcp_request",ascii),ascii);
assert.equal(form("tcp_request",ascii,{response_delimiter:"\\n"}).response_delimiter,"\n");
assert.throws(()=>form("tcp_request",ascii,{response_delimiter:"\\q"}));
assert.deepEqual(form("udp_request",{}, {payload:"00 FF",payload_format:"hex",expected:"00 FF",expected_format:"hex"}),
  {payload:"00 FF",payload_format:"hex",expected:"00 FF",expected_format:"hex"});
assert.deepEqual(form("tcp",{}),{});
assert.deepEqual(form("http_content",{expected:"OK",match:"contains"}),{expected:"OK",match:"contains"});
assert.deepEqual(form("http_request",{}, {method:"POST",status_codes:"200, 204",headers:'{"Content-Type":"application/json"}'}),{method:"POST",status_codes:[200,204],headers:{"Content-Type":"application/json"}});
assert.throws(()=>form("http",{}, {status_codes:"abc"}));
assert.throws(()=>form("http",{}, {headers:"[]"}));
assert.equal(form("tls",{}, {tls_min_days:"0"}).tls_min_days,0);
assert.equal(model.defaultPort("dns"),53);
assert.equal(model.noPort("http_request"),true);
assert.equal(model.noPort("tcp"),false);
for(const type of Object.keys(model.types))assert.deepEqual(form(type,{}),{});
console.log("Step 05 monitor forms: protocol fields, default preservation, CRLF escaping, HEX, HTTP custom headers/status and validation — PASS");
