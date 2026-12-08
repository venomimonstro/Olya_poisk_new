<?php
declare(strict_types=1);
require_once __DIR__.'/Client.php';
/**
 * CMSMarketCore/generic adapter: invoke only after successful persistence,
 * using canonical public URLs resolved by the application, not request input.
 */
final class AionetCMSBridge {
    private \Aionet\Sync\Client $client;
    public function __construct(\Aionet\Sync\Client $client){$this->client=$client;}
    public function changed(?string $oldPublicURL,?string $newPublicURL): bool {
        $ok=true;
        $events=[];
        if($oldPublicURL!==null&&$oldPublicURL!==$newPublicURL)$events[]=[$oldPublicURL,'delete'];
        if($newPublicURL!==null)$events[]=[$newPublicURL,'update'];
        foreach($events as [$url,$action]){
            try{if(!$this->client->enqueue($url,$action))$ok=false;}
            catch(\Throwable $e){$ok=false;}
        }
        if(!$ok)error_log('AIONET Sync: CMS event not queued');
        return $ok;
    }
}
