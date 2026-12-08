<?php
declare(strict_types=1);
namespace Aionet\Sync;

/** Bounded durable local queue; no network call from a CMS save hook. */
final class Client {
    private string $origin;
    private string $endpoint;
    private string $token;
    private string $dir;
    public function __construct(array $config) {
        $this->origin = $config['origin'] ?? '';
        $this->endpoint = $config['endpoint'] ?? '';
        $this->token = $config['token'] ?? '';
        $dir = $config['spool'] ?? '';
        if (!preg_match('~^https://[a-z0-9.-]+$~D', $this->origin) ||
            !preg_match('~^https://[a-z0-9.-]+/sync/v1/events$~D', $this->endpoint) ||
            !preg_match('/^[a-f0-9]{64}$/D', $this->token) ||
            !is_string($dir) || !str_starts_with($dir, '/') || is_link($dir) ||
            !is_dir($dir) || realpath($dir) !== $dir || (fileperms($dir) & 0077) !== 0) {
            throw new \RuntimeException('Invalid AIONET configuration');
        }
        $root = !empty($_SERVER['DOCUMENT_ROOT']) ? realpath($_SERVER['DOCUMENT_ROOT']) : false;
        if ($root && ($dir === $root || str_starts_with($dir, $root . '/'))) {
            throw new \RuntimeException('Spool must be outside web root');
        }
        $this->dir = $dir;
    }
    private function uuid(): string {
        $b = random_bytes(16);
        $b[6] = chr((ord($b[6]) & 15) | 64);
        $b[8] = chr((ord($b[8]) & 63) | 128);
        return vsprintf('%s%s-%s-%s-%s-%s%s%s', str_split(bin2hex($b), 4));
    }
    private function lock(string $name) {
        $path = $this->dir . '/' . $name;
        if (is_link($path)) throw new \RuntimeException('Unsafe lock');
        $f = fopen($path, 'c+');
        if (!$f) throw new \RuntimeException('Queue unavailable');
        chmod($path, 0600);
        if (!flock($f, LOCK_EX | LOCK_NB)) {
            fclose($f); throw new \RuntimeException('Queue busy');
        }
        return $f;
    }
    private function read(): array {
        $p = $this->dir . '/queue.json';
        if (is_link($p)) throw new \RuntimeException('Unsafe queue');
        if (!file_exists($p)) return [];
        if (!is_file($p) || filesize($p) > 512 * 1024) throw new \RuntimeException('Invalid queue');
        $raw = file_get_contents($p, false, null, 0, 512 * 1024 + 1);
        $v = json_decode($raw, true, 16, JSON_THROW_ON_ERROR);
        if (!is_array($v) || !array_is_list($v) || count($v) > 200) throw new \RuntimeException('Invalid queue');
        return $v;
    }
    private function write(array $v): void {
        $data = json_encode($v, JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR);
        if (strlen($data) > 512 * 1024) throw new \RuntimeException('Queue limit');
        $tmp = tempnam($this->dir, '.sync-');
        if ($tmp === false) throw new \RuntimeException('Queue unavailable');
        try {
            chmod($tmp, 0600);
            $f = fopen($tmp, 'wb');
            if (!$f) throw new \RuntimeException('Queue unavailable');
            try {
                if (fwrite($f, $data) !== strlen($data) || !fflush($f) || !fsync($f)) throw new \RuntimeException('Queue write failed');
            } finally { fclose($f); }
            if (!rename($tmp, $this->dir . '/queue.json')) throw new \RuntimeException('Queue replacement failed');
        } finally { if (file_exists($tmp)) unlink($tmp); }
    }
    private function validURL(string $url): bool {
        if (strlen($url)>1024 || !str_starts_with($url,$this->origin.'/')) return false;
        $p=substr($url,strlen($this->origin));
        return strlen($p)<=512 && preg_match('#^/[A-Za-z0-9._~/-]*$#D',$p) &&
          substr_count($p,'/')<=6 && !str_contains($p,'//') &&
          !preg_match('~/(?:[.]|admin(?:/|$)|wp-admin(?:/|$)|wp-login[.]php(?:/|$)|login(?:/|$)|logout(?:/|$)|register(?:/|$)|cart(?:/|$)|checkout(?:/|$)|account(?:/|$)|search(?:/|$)|calendar(?:/|$)|api(?:/|$))~i',$p) &&
          !preg_match('~[.](?:jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$~i',$p);
    }
    public function enqueue(string $url,string $action='update'): bool {
        if (!$this->validURL($url) || !in_array($action,['update','delete'],true)) return false;
        $f=$this->lock('queue.lock');
        try {
            $q=$this->read();
            if (count($q)>=200) throw new \RuntimeException('Queue full');
            // Coalesce only unsent events with the same action; never rewrite an event ID.
            foreach($q as $v)if(!$v['dead']&&$v['event']['action']===$action&&$v['event']['urls']===[$url]&&time()-$v['created']<60)return true;
            $q[]=['event'=>['origin'=>$this->origin,'event_id'=>$this->uuid(),'action'=>$action,'urls'=>[$url]],'created'=>time(),'next'=>time(),'attempts'=>0,'dead'=>false];
            $this->write($q);return true;
        } finally { fclose($f); }
    }
    /** Run via external cron, at most one event per invocation. */
    public function drain(): string {
        $drain=$this->lock('drain.lock');
        try {
            $f=$this->lock('queue.lock');
            try {
                $q=$this->read();$item=null;
                foreach($q as $v) {
                    if (!$v['dead'] && $v['next']<=time()) { $item=$v;break; }
                }
                if ($item===null) return 'idle';
            } finally { fclose($f); }
            $code=0;$ok=false;
            if (time()-$item['created']<6*86400 && $item['event']['origin']===$this->origin) {
                $body='';
                $c=curl_init($this->endpoint);
                if (!$c) throw new \RuntimeException('Transport unavailable');
                try {
                    curl_setopt_array($c,[CURLOPT_POST=>true,CURLOPT_POSTFIELDS=>json_encode($item['event'],JSON_THROW_ON_ERROR),
                      CURLOPT_HTTPHEADER=>['Content-Type: application/json','Authorization: Bearer '.$this->token],
                      CURLOPT_FOLLOWLOCATION=>false,CURLOPT_CONNECTTIMEOUT=>3,CURLOPT_TIMEOUT=>8,CURLOPT_SSL_VERIFYPEER=>true,CURLOPT_SSL_VERIFYHOST=>2,
                      CURLOPT_PROTOCOLS=>CURLPROTO_HTTPS,CURLOPT_PROXY=>'',CURLOPT_WRITEFUNCTION=>static function($handle,$chunk)use(&$body){
                       if(strlen($body)+strlen($chunk)>2048)return 0;$body.=$chunk;return strlen($chunk);
                      }]);
                    $sent=curl_exec($c);$code=(int)curl_getinfo($c,CURLINFO_RESPONSE_CODE);
                    $reply=json_decode($body,true);
                    $ok=$sent===true && $code===200 && is_array($reply) && ($reply['status']??'')==='ok' && isset($reply['queued'],$reply['scheduled'],$reply['ignored']) && is_int($reply['queued']) && is_int($reply['scheduled']) && is_int($reply['ignored']) && min($reply['queued'],$reply['scheduled'],$reply['ignored'])>=0 && $reply['queued']+$reply['scheduled']+$reply['ignored']===1;
                } finally { curl_close($c); }
            }
            $f=$this->lock('queue.lock');
            try {
                $q=$this->read();
                foreach ($q as $i=>&$v) {
                    if ($v['event']['event_id']!==$item['event']['event_id']) continue;
                    if ($ok) { unset($q[$i]);break; }
                    $v['attempts']++;
                    $v['dead']=time()-$v['created']>=6*86400 || $v['attempts']>=16 || in_array($code,[400,409,415,422],true);
                    $v['next']=time()+min(3600,60*(2**min(6,$v['attempts'])));
                    break;
                }
                unset($v);$this->write(array_values($q));
            } finally { fclose($f); }
            return $ok?'delivered':'retry_or_dead';
        } finally { fclose($drain); }
    }
    public function counts(): array {
        $f=$this->lock('queue.lock');
        try{$q=$this->read();$dead=0;foreach($q as $v)if($v['dead'])$dead++;return ['pending'=>count($q)-$dead,'dead'=>$dead];}
        finally{fclose($f);}
    }
}
