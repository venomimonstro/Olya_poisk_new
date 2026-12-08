<?php
declare(strict_types=1);
require_once __DIR__.'/Client.php';
/**
 * Register only reviewed public infoblocks. Resolver must use the site's
 * actual canonical router, return absolute public URL or null. Never
 * derive host from HTTP_HOST. Do not register on private infoblocks.
 */
function aionet_bitrix_register(\Aionet\Sync\Client $client,array $iblocks,callable $canonical): void {
    $before=[];
    $url=static function(int $id)use($iblocks,$canonical): ?string {
        try {
        if($id<1 || !\Bitrix\Main\Loader::includeModule('iblock'))return null;
        $row=\CIBlockElement::GetList([],['ID'=>$id],false,false,['ID','IBLOCK_ID','ACTIVE','ACTIVE_FROM','ACTIVE_TO'])->Fetch();
        if(!$row || !in_array((int)$row['IBLOCK_ID'],$iblocks,true)||$row['ACTIVE']!=='Y')return null;
        // The site-specific resolver must also respect dates, permissions,
        // section visibility, noindex and routing.
        return $canonical($id,$row);
        } catch(\Throwable $e){error_log('AIONET Sync: canonical resolver unavailable');return null;}
    };
    $queue=static function($value,$action)use($client):void{
        if(!is_string($value)||$value==='')return;
        try{if(!$client->enqueue($value,$action))error_log('AIONET Sync: URL not admitted');}
        catch(\Throwable $e){error_log('AIONET Sync: queue unavailable');}
    };
    AddEventHandler('iblock','OnBeforeIBlockElementUpdate',static function(&$fields)use(&$before,$url){
        $id=(int)($fields['ID']??0);if($id>0)$before[$id]=$url($id);
    });
    $after=static function(&$fields)use(&$before,$url,$queue){
        if(empty($fields['RESULT']))return;
        $id=(int)($fields['ID']??(is_numeric($fields['RESULT'])?$fields['RESULT']:0));$old=$before[$id]??null;unset($before[$id]);$new=$url($id);
        if($old&&$old!==$new)$queue($old,'delete');
        if($new)$queue($new,'update');
    };
    AddEventHandler('iblock','OnAfterIBlockElementAdd',$after);
    AddEventHandler('iblock','OnAfterIBlockElementUpdate',$after);
    AddEventHandler('iblock','OnBeforeIBlockElementDelete',static function($id)use(&$before,$url){$before[(int)$id]=$url((int)$id);});
    AddEventHandler('iblock','OnAfterIBlockElementDelete',static function($fields)use(&$before,$queue){
        $id=(int)($fields['ID']??0);$old=$before[$id]??null;unset($before[$id]);if($old)$queue($old,'delete');
    });
}
