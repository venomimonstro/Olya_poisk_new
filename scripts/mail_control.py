#!/usr/bin/env python3
"""Fixed-operation root bridge. Only the private operator UID may use it."""
import email.message
import fcntl
import ipaddress
import json
import os
import pathlib
import pwd
import re
import smtplib
import socket
import ssl
import struct
import subprocess
import threading
import time

BASE=pathlib.Path("/opt/oly/mail-control")
CONF=pathlib.Path("/etc/oly/identity.json")
SECRET=pathlib.Path("/etc/oly/secrets/id/smtp_password")
DROP=pathlib.Path("/etc/systemd/system/oly-id.service.d/90-aionet-public.conf")
UID=pwd.getpwnam("oly-source-admin").pw_uid
LOCK=threading.Lock()
busy=False
message=""
updated=""
last_test=0
last_save=0
def cfg():
    if CONF.is_symlink() or not CONF.is_file():return {}
    return json.loads(CONF.read_text())
def status():
    c=cfg()
    active=subprocess.run(["systemctl","is-active","--quiet","oly-id.service"],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=2).returncode==0
    return dict(host=c.get("smtp_host",""),sender=c.get("smtp_from",""),user=c.get("smtp_user",""),configured=bool(c and SECRET.is_file()),active=active,busy=busy,message=message,updated=updated)
def valid_address(s):
    return isinstance(s,str) and len(s)<=254 and bool(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._+%-]{0,63}@[A-Za-z0-9][A-Za-z0-9.-]{1,251}\.[A-Za-z0-9-]{2,63}",s)) and ".." not in s
def validate(d):
    a=d.get("action")
    if a=="status":return set(d)=={"action"}
    if a=="test":return set(d)=={"action","recipient"} and valid_address(d["recipient"])
    if a!="save" or set(d)!={"action","host","sender","user","password"}:return False
    h,s,u,p=(d[k] for k in ("host","sender","user","password"))
    return all(isinstance(v,str) for v in (h,s,u,p)) and len(h)<=253 and bool(re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.-]{1,251}[a-zA-Z0-9]",h)) and "." in h and ".." not in h and valid_address(s) and 1<=len(u)<=254 and len(p)<=512 and not any(ch in u+p for ch in "\r\n\x00")
def public_ips(host):
    ips={ipaddress.ip_address(x[4][0]) for x in socket.getaddrinfo(host,465,type=socket.SOCK_STREAM)}
    if not ips or any(not ip.is_global for ip in ips):raise ValueError("nonpublic SMTP endpoint")
    return sorted(str(x) for x in ips)
def check_smtp(host,user,password,from_addr,recipient=None):
    # Pin the connection to a validated address while retaining hostname TLS verification.
    ips=public_ips(host)
    class PinnedSMTP(smtplib.SMTP_SSL):
        def _get_socket(self,hostname,port,timeout):
            sock=socket.create_connection((ips[0],port),timeout)
            try:return self.context.wrap_socket(sock,server_hostname=hostname)
            except BaseException:sock.close();raise
    with PinnedSMTP(host,465,timeout=8,context=ssl.create_default_context()) as smtp:
        smtp.login(user,password)
        if recipient:
            msg=email.message.EmailMessage()
            msg["From"]=from_addr;msg["To"]=recipient;msg["Subject"]="AIONET — проверка SMTP"
            msg.set_content("Тестовое письмо из панели управления AIONET. Настройки SMTP работают.")
            if smtp.send_message(msg):raise RuntimeError("recipient refused")
def snapshot(path):
    if path.is_symlink():raise ValueError("symlink")
    return (path.read_bytes(),path.stat().st_mode&0o777) if path.exists() else None
def restore(path,old):
    import tempfile
    if old is None:
        path.unlink(missing_ok=True);return
    path.parent.mkdir(parents=True,exist_ok=True)
    fd,name=tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd,"wb") as f:
            os.fchmod(f.fileno(),old[1]);f.write(old[0]);f.flush();os.fsync(f.fileno())
        os.replace(name,path)
    finally:
        if os.path.exists(name):os.unlink(name)
def run(d,operation_lock):
    global busy,message,updated
    try:
        if d["action"]=="test":
            c=cfg()
            check_smtp(c["smtp_host"],c["smtp_user"],SECRET.read_text().strip(),c["smtp_from"],d["recipient"])
            result="Тестовое письмо принято SMTP-сервером. Проверьте входящие и спам."
        else:
            c=cfg();password=d["password"]
            if not password:
                if (d["host"].lower(),d["sender"],d["user"])!=(c.get("smtp_host"),c.get("smtp_from"),c.get("smtp_user")):raise ValueError("password required for new account")
                password=SECRET.read_text().strip()
            check_smtp(d["host"].lower(),d["user"],password,d["sender"])
            old={p:snapshot(p) for p in (CONF,SECRET,DROP)}
            try:
                data={k:d[k] for k in ("host","sender","user","password")}
                # No arguments or output contain SMTP credentials.
                subprocess.run(["bash",str(BASE/"scripts/install_aionet_id.sh"),"--from-admin"],cwd=BASE,input=json.dumps(data).encode(),stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=240,check=True)
            except BaseException:
                for p,v in old.items():restore(p,v)
                subprocess.run(["systemctl","daemon-reload"],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=10)
                if old[CONF] is not None:subprocess.run(["systemctl","restart","oly-id.service"],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=30)
                raise
            result="SMTP проверен, настройки сохранены, служба регистрации подключена."
    except smtplib.SMTPAuthenticationError:result="SMTP отклонил логин или пароль приложения. Настройки не изменены."
    except (ssl.SSLError,OSError,smtplib.SMTPException):result="Ошибка SMTP/TLS или получателя. Проверьте сервер, порт 465 и доступность почты."
    except Exception:result="Операция не выполнена. Проверьте настройки и журнал службы AIONET ID; секреты не выводятся."
    with LOCK:
        busy=False;message=result;updated=time.strftime("%Y-%m-%d %H:%M:%S UTC",time.gmtime())
    operation_lock.close()
def handle(conn):
    global busy,message,last_save,last_test
    with conn:
        conn.settimeout(3)
        pid,uid,gid=struct.unpack("3i",conn.getsockopt(socket.SOL_SOCKET,socket.SO_PEERCRED,12))
        if uid!=UID:return
        raw=conn.makefile("rb").readline(8193)
        if not raw or len(raw)>8192:return
        d=json.loads(raw)
        if not isinstance(d,dict) or not validate(d):
            conn.sendall(b'{"message":"Invalid request"}\n');return
        with LOCK:
            if d["action"]!="status":
                now=time.monotonic()
                if busy:pass
                elif (d["action"]=="save" and last_save and now-last_save<15) or (d["action"]=="test" and last_test and now-last_test<60):
                    message="Лимит операций. Повторите позднее."
                else:
                    operation_lock=open("/run/lock/aionet-mail-operation.lock","a")
                    try:fcntl.flock(operation_lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
                    except BlockingIOError:
                        operation_lock.close();message="Выполняется обновление службы. Повторите позднее."
                    else:
                        if d["action"]=="save":last_save=now
                        else:last_test=now
                        busy=True;message="Операция запущена. Обновите страницу для результата."
                        threading.Thread(target=run,args=(d,operation_lock),daemon=True).start()
            answer=status()
        conn.sendall(json.dumps(answer,ensure_ascii=False).encode()+b"\n")
def main():
    # Socket created by systemd; root owns it, only operator group may connect.
    if int(os.environ.get("LISTEN_PID","0"))!=os.getpid() or os.environ.get("LISTEN_FDS")!="1":raise SystemExit("systemd socket required")
    sock=socket.socket(fileno=3)
    while True:
        conn,_=sock.accept()
        try:handle(conn)
        except Exception:conn.close()
if __name__=="__main__":main()
