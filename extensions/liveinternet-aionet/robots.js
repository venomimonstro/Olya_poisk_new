/* Conservative robots gate for optional sequential navigation. */
(function(root){
 function parse(raw){
  if(typeof raw!=="string"||raw.length>512000)throw Error("robots.txt слишком большой");
  const groups=[];let current=null,hasRules=false;
  for(const line0 of raw.split(/\r?\n/)){
   const line=line0.split("#")[0].trim();if(!line)continue;
   const i=line.indexOf(":");if(i<1)continue;
   const name=line.slice(0,i).trim().toLowerCase(),value=line.slice(i+1).trim();
   if(name==="user-agent"){
    if(!current||hasRules){current={agents:[],rules:[],delay:0};groups.push(current);hasRules=false}
    current.agents.push(value.toLowerCase());continue;
   }
   if(!current)continue;
   if(name==="allow"||name==="disallow"){hasRules=true;if(value)current.rules.push({allow:name==="allow",value})}
   if(name==="crawl-delay"){hasRules=true;const n=Number(value);if(!Number.isFinite(n)||n<0||n>120)throw Error("Неизвестное ограничение crawl-delay");current.delay=Math.max(current.delay,n)}
  }
  // Apply wildcard and explicit OLYBot groups conservatively. Never override
  // a disallow by selecting a different identity; no user-agent spoofing.
  const selected=groups.filter(g=>g.agents.some(a=>a==="*"||a==="olybot"||a==="chrome"||a==="google-chrome"));
  return {rules:selected.flatMap(g=>g.rules),delay:Math.max(5,...selected.map(g=>g.delay))};
 }
 function permits(rules,url){
  const u=new URL(url),path=u.pathname+u.search;let best=-1,allow=true;
  for(const r of rules){
   const end=r.value.endsWith("$"),s=end?r.value.slice(0,-1):r.value;
   let pattern="^";for(const ch of s){if(ch==="*")pattern+=".*";else if("\\^$.*+?()[]{}|".includes(ch))pattern+="\\"+ch;else pattern+=ch}if(end)pattern+="$";
   if(new RegExp(pattern).test(path)){const n=s.replace(/\*/g,"").length;if(n>best||n===best&&!r.allow){best=n;allow=r.allow}}
  }
  return allow;
 }
 root.AionetRobots={parse,permits};
})(globalThis);
