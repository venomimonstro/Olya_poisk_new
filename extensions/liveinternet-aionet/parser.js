/* Parse only explicit statistics links; no generic outbound/footer links. */
(function(root){
 const allowed=new Set(["liveinternet.ru","www.liveinternet.ru","www1.liveinternet.ru","www2.liveinternet.ru"]);
 const blocked=new Set(["liveinternet.ru","yadro.ru"]);
 function domain(raw,base){
  try{
   const u=new URL(raw,base);
   if(!["https:","http:"].includes(u.protocol)||!allowed.has(u.hostname)||u.username||u.password||u.port||!u.pathname.startsWith("/stat/"))return "";
   const value=decodeURIComponent(u.pathname.slice(6).split("/")[0]).trim();
   if(!value||/[\s/@:#?]/u.test(value))return "";
   const h=new URL("https://"+value).hostname.toLowerCase().replace(/^www\./,"");
   if(blocked.has(h)||h.length>253||!(/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.(?:ru|su|xn--p1ai)$/.test(h)))return "";
   return h;
  }catch{return ""}
 }
 function extract(doc,base){
  const out=new Set();
  for(const a of doc.querySelectorAll("a[href],area[href],a[data-href],a[data-url],area[data-href],area[data-url]")){
   for(const key of ["href","data-href","data-url"]){const raw=a.getAttribute(key);if(raw){const h=domain(raw,base);if(h)out.add(h)}}
  }
  return [...out].sort();
 }
 function nextLink(doc,raw){
  const here=new URL(raw),n=Number(here.searchParams.get("page")||1);
  if(!Number.isSafeInteger(n)||n<1)return "";
  for(const a of doc.querySelectorAll("a[href],link[rel=next][href]")){
   try{const u=new URL(a.getAttribute("href"),here);if(u.origin!==here.origin||u.username||u.password||u.hash||u.pathname.replace(/index\.html$/,"")!==here.pathname.replace(/index\.html$/,""))continue;
    if([...u.searchParams.keys()].length===1&&u.searchParams.get("page")===String(n+1))return u.href
   }catch{}
  }
  return "";
 }
 root.AionetRating={domain,extract,nextLink};
})(globalThis);
