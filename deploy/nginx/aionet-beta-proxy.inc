# Shared public beta proxy settings. Include only from reviewed TLS server.
access_log off;
limit_req zone=aionet_beta_ip burst=6 nodelay;
limit_req zone=aionet_beta_total burst=20 nodelay;
limit_req_status 429;
limit_conn aionet_beta_conn 4;
limit_conn_status 429;
limit_except GET { deny all; }
client_max_body_size 1k;
client_body_timeout 5s;
proxy_pass http://127.0.0.1:8080;
proxy_http_version 1.1;
proxy_set_header Host $host;
proxy_set_header Connection "";
proxy_set_header X-Aionet-Edge beta-v1;
proxy_set_header X-Forwarded-For "";
proxy_set_header X-Real-IP "";
proxy_set_header Cookie "";
proxy_set_header Authorization "";
proxy_connect_timeout 1s;
proxy_read_timeout 3s;
proxy_send_timeout 3s;
proxy_cache off;
