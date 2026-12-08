<?php
declare(strict_types=1);
require_once __DIR__.'/Client.php';
require_once __DIR__.'/CMSMarketCore.php';
function check($ok){if(!$ok)throw new RuntimeException('test failed');}
$dir=sys_get_temp_dir().'/aionet-sync-'.bin2hex(random_bytes(8));mkdir($dir,0700);
try {
 $c=new \Aionet\Sync\Client(['origin'=>'https://example.org','endpoint'=>'https://id.example.net/sync/v1/events','token'=>str_repeat('a',64),'spool'=>$dir]);
 check(!$c->enqueue('https://evil.example/a'));check(!$c->enqueue('https://example.org/admin/x'));check(!$c->enqueue('https://example.org/a?q=x'));
 check($c->enqueue('https://example.org/a'));check($c->enqueue('https://example.org/a'));
 $bridge=new AionetCMSBridge($c);check($bridge->changed('https://example.org/a','https://example.org/b'));
 $q=json_decode(file_get_contents($dir.'/queue.json'),true,16,JSON_THROW_ON_ERROR);
 check(count($q)===3);check($q[1]['event']['action']==='delete');check($q[2]['event']['action']==='update');
 check(count(array_unique(array_column(array_column($q,'event'),'event_id')))===3);
 check(!str_contains(file_get_contents($dir.'/queue.json'),str_repeat('a',64)));
 check($c->counts()===['pending'=>3,'dead'=>0]);
 echo "PASS queue and CMS bridge\n";
}finally{foreach(glob($dir.'/*') as $file)unlink($file);rmdir($dir);}
