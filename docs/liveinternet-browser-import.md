# LiveInternet: import from a rendered rating
The VPS has returned HTTP 429 on robots.txt. This tool does not circumvent the restriction or send requests. On an ordinarily accessible rating page, copy the following expression into the browser developer console to read links from the already rendered DOM:

```js
Array.from(new Set(Array.from(document.querySelectorAll('a[href]')).map(a=>a.href).filter(v=>{try{const u=new URL(v);return /^(www[12]?\.)?liveinternet\.ru$/.test(u.hostname)&&u.pathname.startsWith('/stat/')}catch{return false}}))).join('\n')
```
Paste the output into the existing saved-page import form (one rating page at a time). The Go parser validates origins, excludes known aggregators and deduplicates. The catalog job must be active or awaiting a snapshot. New registrations require the existing admission flow. If the expression returns zero, use a saved rendered HTML fragment in the same form; report the actual markup for a parser revision. No automatic navigation or requests are performed.
