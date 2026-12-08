<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli' || $argc!==3 || !in_array($argv[1],['drain','status'],true)) exit(2);
require_once __DIR__.'/Client.php';
try {
    if(!str_starts_with($argv[2],'/') || is_link($argv[2]) || !is_file($argv[2]) || (fileperms($argv[2])&0077)!==0) throw new RuntimeException('Unsafe config');
    $c=new \Aionet\Sync\Client(require $argv[2]);
    echo json_encode($argv[1]==='drain'?['result'=>$c->drain()]:$c->counts(),JSON_THROW_ON_ERROR).PHP_EOL;
} catch(Throwable $e){fwrite(STDERR,"AIONET Sync: operation failed\n");exit(1);}
