#!/usr/bin/env python3
"""Prepare a loopback-only HTTPS test vhost; no public certificate issuance."""
import argparse
import json
import os
import pathlib
import subprocess
import sys
sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap
from host_safety import verify_tls_pair

def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('plan','setup'))
    args=a.parse_args()
    if os.geteuid()!=0:raise ValueError('root required')
    root=pathlib.Path('/etc/oly/tls')
    cert=root/'localhost.crt';key=root/'localhost.key'
    dest=pathlib.Path('/etc/oly/nginx/private-tls.conf')
    raw=f"""# Review and include in an isolated Nginx http block; no public listener.
server {{
 listen 127.0.0.1:8443 ssl;
 server_name localhost;
 ssl_certificate {cert};
 ssl_certificate_key {key};
 ssl_protocols TLSv1.2 TLSv1.3;
 access_log off;
 error_log /var/log/nginx/aionet-private-tls-error.log crit;
 location = /readyz {{ return 404; }}
 location ^~ /internal/ {{ return 404; }}
 location / {{
  limit_except GET {{ deny all; }}
  proxy_pass http://127.0.0.1:8080;
  include /etc/oly/nginx/private-proxy.inc;
 }}
}}
""".encode()
    if args.mode=='setup':
        if os.environ.get('AIONET_TLS')!='REVIEWED_LOOPBACK_PRIVATE_TLS':raise ValueError('private TLS confirmation required')
        root.mkdir(mode=0o700,exist_ok=True);bootstrap.secure_dir(root)
        if root.stat().st_mode&0o077:raise ValueError('private TLS directory required')
        if not cert.exists() and not key.exists():
            subprocess.run(['/usr/bin/openssl','req','-x509','-newkey','rsa:3072','-nodes','-days','30','-subj','/CN=localhost',
                '-addext','subjectAltName=DNS:localhost,IP:127.0.0.1','-addext','basicConstraints=critical,CA:FALSE',
                '-keyout',str(key),'-out',str(cert)],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=60)
        bootstrap.read(cert);bootstrap.read(key)
        if key.stat().st_mode&0o077:raise ValueError('private key not protected')
        verify_tls_pair(cert,key)
        subprocess.run(['/usr/bin/openssl','x509','-in',str(cert),'-checkend','86400','-noout'],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=10)
        if dest.exists() or dest.is_symlink():
            if bootstrap.read(dest)!=raw:raise ValueError('unmanaged TLS configuration')
        else:bootstrap.atomic(dest,raw,0o644)
    print(json.dumps({'mode':args.mode,'config':str(dest),'certificate':str(cert),'public_access_enabled':False,'nginx_reloaded':False}))
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,subprocess.SubprocessError):
        print('Private TLS preparation refused or failed.',file=sys.stderr);sys.exit(1)
