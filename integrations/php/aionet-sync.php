<?php
/**
 * Plugin Name: AIONET Sync
 * Description: Queue public WordPress URL change hints for AIONET.
 * Version: 1.0.0
 * Requires PHP: 8.1
 * Requires at least: 5.6
 */
if (!defined('ABSPATH')) exit;
require_once __DIR__.'/Client.php';
function aionet_sync_client(): \Aionet\Sync\Client {
    if (!defined('AIONET_SYNC_CONFIG') || !is_string(AIONET_SYNC_CONFIG)) throw new RuntimeException('Config unavailable');
    if (!str_starts_with(AIONET_SYNC_CONFIG,'/') || is_link(AIONET_SYNC_CONFIG) || !is_file(AIONET_SYNC_CONFIG) || (fileperms(AIONET_SYNC_CONFIG)&0077)!==0) throw new RuntimeException('Unsafe config');
    return new \Aionet\Sync\Client(require AIONET_SYNC_CONFIG);
}
function aionet_sync_public($post): bool {
    return $post instanceof WP_Post && $post->post_status==='publish' && $post->post_password==='' &&
      (string)get_option('blog_public')==='1' && is_post_type_viewable($post->post_type) && $post->post_type!=='attachment';
}
function aionet_sync_enqueue($url,$action): void {
    if (!is_string($url) || !$url) return;
    try { if (!aionet_sync_client()->enqueue($url,$action)) error_log('AIONET Sync: URL not admitted'); }
    catch (Throwable $e) { error_log('AIONET Sync: queue unavailable'); }
}
$GLOBALS['aionet_sync_previous']=[];
add_action('pre_post_update',static function($id){
    $p=get_post($id);if(aionet_sync_public($p))$GLOBALS['aionet_sync_previous'][$id]=get_permalink($p);
},10,1);
add_action('wp_after_insert_post',static function($id,$post,$update,$before){
    if(wp_is_post_revision($id)||wp_is_post_autosave($id))return;
    $old=$GLOBALS['aionet_sync_previous'][$id]??null;unset($GLOBALS['aionet_sync_previous'][$id]);
    $new=aionet_sync_public($post)?get_permalink($post):null;
    if($old&&$old!==$new)aionet_sync_enqueue($old,'delete');
    if($new)aionet_sync_enqueue($new,'update');
},10,4);
add_action('before_delete_post',static function($id,$post){
    if(aionet_sync_public($post))$GLOBALS['aionet_sync_previous'][$id]=get_permalink($post);
},10,2);
add_action('deleted_post',static function($id){
    $old=$GLOBALS['aionet_sync_previous'][$id]??null;unset($GLOBALS['aionet_sync_previous'][$id]);
    if($old)aionet_sync_enqueue($old,'delete');
},10,1);
