"use strict";
(function(factory){
  const model=factory();
  if(typeof module==="object"&&module.exports)module.exports=model;
  else window.NCMFormModel=model;
})(function(){
  const types={icmp:"ICMP Ping",tcp:"TCP Port",tcp_request:"TCP Request–Response",udp_request:"UDP Request–Response",http:"HTTP / HTTPS",http_content:"HTTP Content",http_request:"HTTP Custom Request",dns:"DNS Lookup",tls:"TLS Certificate",mqtt:"MQTT Round-trip"};
  const select=(key,label,values,def="",help="")=>({key,label,kind:"select",values,def,help});
  const field=(key,label,kind="text",def="",help="",extra={})=>({key,label,kind,def,help,...extra});
  const formats=[["ascii","ASCII / UTF-8"],["hex","HEX"]];
  const terminators=[["none","None"],["cr","CR"],["lf","LF"],["crlf","CRLF"]];
  const matches=[["exact","Exact match"],["contains","Contains"],["regex","Regular expression"],["any","Any nonempty response"]];
  const payload=[
    select("payload_format","Send format",formats,"ascii"),
    select("send_terminator","Append terminator",terminators,"none"),
    field("payload","Send message","textarea","","Enter a safe test payload.",{wide:true}),
  ];
  const response=[
    select("match","Response validation",matches,"exact"),
    select("expected_format","Expected format",formats,"ascii"),
    field("expected","Expected response","textarea","","Not required for Any response.",{wide:true}),
  ];
  const framing=[
    select("response_mode","TCP response framing",[["","Automatic (exact / any)"],["length","Fixed byte length"],["delimiter","Delimiter"],["eof","Peer closes connection"],["first_byte","First byte (any only)"]],"","Contains / regex require explicit framing."),
    field("response_bytes","Response length (bytes)","number",0,"0 = automatic for exact match.",{min:0,max:1048576}),
    field("response_delimiter","Response delimiter","escaped","","Use escaped characters, e.g. \\r\\n; delimiter is stripped before match."),
  ];
  const maxResponse=field("max_response_bytes","Max response bytes","number",65536,"Limit of response body/frame.",{min:1,max:1048576});
  const tlsTrust=[
    field("ca_file","Trusted CA PEM file","text","","Optional path on the Linux NCM server.",{wide:true}),
    field("server_name","TLS server name / SNI","text","","Optional certificate hostname override.")
  ];
  const httpCommon=[
    field("status_codes","Expected status codes","csv",[],"Blank accepts HTTP 200–299; example: 200,204."),
    field("follow_redirects","Follow same-origin redirects","checkbox",false,"Off by default."),
    field("headers","HTTP headers","json",{},"JSON object; avoid storing secrets.",{wide:true}),
  ];
  function fields(type){
    switch(type){
      case "icmp":case "tcp":return [];
      case "tcp_request":return [...payload,...response,...framing,maxResponse];
      case "udp_request":return [...payload,...response,maxResponse];
      case "http":return [select("method","HTTP method",[["GET","GET"],["HEAD","HEAD"]],"GET"),...httpCommon,...tlsTrust];
      case "http_content":return [select("method","HTTP method",[["GET","GET"]],"GET"),...httpCommon,...response,maxResponse,...tlsTrust];
      case "http_request":return [
        select("method","HTTP method",["GET","HEAD","POST","PUT","PATCH","DELETE","OPTIONS"].map(x=>[x,x]),"GET"),
        ...httpCommon,...payload,select("match","Response validation",[["","Status only"],...matches],""),
        ...response.slice(1),maxResponse,...tlsTrust
      ];
      case "dns":return [
        field("dns_name","DNS record name","text","","Example: db.internal"),
        select("dns_type","Record type",["A","AAAA","CNAME","TXT","MX","NS"].map(x=>[x,x]),"A"),
        field("dns_expected","Expected answer","text","","Blank accepts any valid result of this type.",{wide:true}),
      ];
      case "tls":return [field("tls_min_days","Minimum valid days","number",14,"0 checks validity only.",{min:0,max:3650}),...tlsTrust];
      case "mqtt":return [
        field("mqtt_topic_prefix","Dedicated test topic prefix","text","","Example: ncm/health (no wildcards).",{wide:true}),
        field("mqtt_tls","Use TLS","checkbox",false,"Use TLS when credentials are configured."),
        field("mqtt_username","MQTT username","text","","Optional."),
        field("mqtt_password_env","Password environment variable","text","","Variable name only; do not enter the password."),
        ...tlsTrust
      ];
      default:throw new Error("Unsupported monitoring type");
    }
  }
  const noPort=type=>type==="icmp"||type==="http"||type==="http_content"||type==="http_request";
  const defaultPort=type=>({dns:53,tls:443,mqtt:1883}[type]||0);
  function display(f,value){
    if(value===undefined)value=f.def;
    switch(f.kind){
      case "json":return JSON.stringify(value,null,2);
      case "csv":return value.join(", ");
      case "escaped":return JSON.stringify(value).slice(1,-1);
      case "checkbox":return Boolean(value);
      default:return String(value??"");
    }
  }
  function parse(f,value){
    switch(f.kind){
      case "checkbox":return Boolean(value);
      case "number":{
        if(String(value).trim()==="")return f.def;
        const n=Number(value);
        if(!Number.isInteger(n)||n<f.min||n>f.max)throw new Error(f.label+" must be "+f.min+"–"+f.max);
        return n;
      }
      case "json":{
        let parsed;
        try{parsed=JSON.parse(value||"{}");}catch{throw new Error(f.label+" must be a JSON object.");}
        if(!parsed||Array.isArray(parsed)||typeof parsed!=="object"||Object.values(parsed).some(v=>typeof v!=="string"))throw new Error(f.label+" must be an object of text values.");
        return parsed;
      }
      case "csv":{
        if(!String(value).trim())return [];
        const values=String(value).split(",").map(s=>s.trim());
        if(values.some(s=>!/^\d+$/.test(s)||Number(s)<100||Number(s)>599))throw new Error("Status codes must be comma-separated numbers 100–599.");
        return values.map(Number);
      }
      case "escaped":{
        try{return JSON.parse('"'+value+'"');}catch{throw new Error("Response delimiter must use valid JSON escapes (e.g. \\r\\n).");}
      }
      default:return String(value??"");
    }
  }
  function serialize(type,base,values){
    const result={...base};
    for(const f of fields(type)){
      const value=parse(f,values[f.key]);
      if(Object.hasOwn(base,f.key)||JSON.stringify(value)!==JSON.stringify(f.def))result[f.key]=value;
      else delete result[f.key];
    }
    return result;
  }
  function options(raw){
    const parsed=JSON.parse(raw||"{}");
    if(!parsed||Array.isArray(parsed)||typeof parsed!=="object")throw new Error("Saved options must be a JSON object.");
    return parsed;
  }
  return {types,fields,noPort,defaultPort,display,serialize,options};
});
