#!/usr/bin/env python3
"""Build thematic AIONET seed files from a local official Curlie TSV archive.
Attribution: Curlie.org, https://www.curlie.org/ (CC BY 3.0).
No website is contacted, approved, or represented as freshly verified.
"""
import argparse
import csv
import io
import json
import pathlib
import tarfile
import unicodedata
from urllib.parse import unquote, urlsplit
from prepare_curlie_seeds import origin

# Prefer narrow category matches before broader commercial groups.
RULES = [
 ("auto","Авто и мото",("автомобил","автосервис","автозапчаст","мотоцикл","автотранспорт")),
 ("realty","Недвижимость",("недвижимост","риелтор","риэлтор","новостро")),
 ("health","Здоровье",("здоровье","медицин","здравоохран","стоматолог","аптеки","клиники")),
 ("education","Образование",("образован","университет","обучение","репетитор","школы")),
 ("construction","Строительство и ремонт",("строительств","стройматериал","ремонт и отделка","ремонт дома")),
 ("it","ИТ и связь",("компьютеры","информационные технологии","программирован","программное обеспечение","телекоммуникац","интернет")),
 ("finance","Финансы",("финансовые услуги","финансы","банки","инвестиции","страхован","бухгалтер")),
 ("travel","Путешествия",("туризм","путешеств","гостиниц","отели","туристическ")),
 ("sport","Спорт",("спорт","фитнес","футбол","хоккей")),
 ("food","Еда и рестораны",("продукты питания","общественное питание","кулинари","гастрономи","ресторан","кафе")),
 ("beauty","Красота",("красота","косметик","косметологи","парикмахер","салоны красоты")),
 ("jobs","Работа",("трудоустрой","работа","кадры","вакансии","рекрутинг")),
 ("media","СМИ",("новости и сми","газеты","журналы","информационные агентства")),
 ("trade","Торговля",("покупки","розничная торговля","оптовая торговля","электронная коммерция","потребительские товары")),
]
EXCLUDED = ("avito.ru","cian.ru","domclick.ru","youla.ru","ozon.ru","wildberries.ru","wb.ru","market.yandex.ru","sbermegamarket.ru","megamarket.ru","hh.ru","superjob.ru","t.me","telegram.me","rutube.ru","youtube.com","wikipedia.org","blogspot.com","wordpress.com","narod.ru","ucoz.ru","uoz.ru","sites.google.com","drom.ru","auto.ru","banki.ru","sravni.ru","zoon.ru","profi.ru","otzovik.com","irecommend.ru","pikabu.ru")
BAD_SECTIONS = ("для взрослых","азартные игры","казино","букмекер","наркотики","порнограф","эротик","дорвеи","спам","торговля ссылками","доски объявлений","каталоги сайтов","поисковые системы","агрегаторы")
def normalize(s):
    return " ".join(unicodedata.normalize("NFKC",unquote(s)).lower().replace("_"," ").replace("ё","е").split())

def classify(path):
    path=normalize(path)
    if not path.startswith("world/russian/") or any(x in path for x in BAD_SECTIONS):
        return None
    segments=path.split("/")[2:]
    # A specific leaf category wins over broad ancestors.
    for segment in reversed(segments):
        for key,_,needles in RULES:
            if any(normalize(n) in segment for n in needles):
                return key
    return None

def records(archive, suffix):
    with tarfile.open(archive,"r|*") as t:
        for member in t:
            if not member.isfile() or not member.name.lower().endswith(suffix):
                continue
            handle=t.extractfile(member)
            if handle is not None:
                with io.TextIOWrapper(handle,encoding="utf-8-sig",errors="strict",newline="") as stream:
                    yield from csv.reader(stream,delimiter="\t")

def host_key(value):
    h=urlsplit(value).hostname
    return h[4:] if h.startswith("www.") else h

def allowed_host(value):
    h=host_key(value)
    return not any(h==x or h.endswith("."+x) for x in EXCLUDED)

def prepare(archive,limit):
    cats={}
    for row in records(archive,"-s.tsv"):
        if len(row)<2 or not row[0].isdigit():
            continue
        category=classify(row[1])
        if category:
            cats[row[0]]=(category,row[1])
    if not cats:
        raise ValueError("No matching World/Russian categories; check archive format")
    pools={k:{} for k,_,_ in RULES}
    for row in records(archive,"-c.tsv"):
        if len(row)<4 or row[3] not in cats:
            continue
        raw,title,description,cid=row[:4]
        key,category=cats[cid]
        if not title.strip() or not description.strip():
            continue
        # The directory has editorial descriptions; these are not spam verdicts.
        if any(s in normalize(title) for s in ("дорвей","агрегатор объявлений","каталог сайтов","букмекер","казино")):
            continue
        v=origin(raw,("ru","su","xn--p1ai"))
        if not v or not allowed_host(v):
            continue
        u=urlsplit(raw)
        if u.query or u.fragment:
            continue
        root=u.path in ("","/")
        # Keep the actual listed scheme and host, not guessed HTTPS upgrades.
        rank=(not root,not v.startswith("https://"),len(u.path),-min(len(description),200),v)
        candidate={"origin":v,"title":title,"directory_path":category,"listed_url":raw}
        h=host_key(v)
        old=pools[key].get(h)
        if old is None or rank<old[0]:
            pools[key][h]=(rank,candidate)
    selected={k:[] for k,_,_ in RULES}
    seen=set()
    # Scarce categories receive first choice. Never pad with unrelated domains.
    for key in sorted(pools,key=lambda k:(len(pools[k]),k)):
        for h,(_,candidate) in sorted(pools[key].items(),key=lambda x:x[1][0]):
            if h in seen:
                continue
            seen.add(h)
            selected[key].append(candidate)
            if len(selected[key])==limit:
                break
    return selected

def export(selected,dest,limit):
    dest.mkdir(mode=0o700,parents=True,exist_ok=False)
    counts={}
    for key,name,_ in RULES:
        rows=selected[key]
        counts[name]={"selected":len(rows),"target":limit}
        (dest/(key+".txt")).write_text("".join(r["origin"]+"\n" for r in rows),encoding="utf-8")
    # Interleave topics in the combined file for breadth-first root admission.
    combined=[selected[key][i] for i in range(limit) for key,_,_ in RULES if i<len(selected[key])]
    (dest/"ALL.txt").write_text("".join(r["origin"]+"\n" for r in combined),encoding="utf-8")
    with (dest/"sources.tsv").open("w",encoding="utf-8",newline="") as f:
        writer=csv.writer(f,delimiter="\t")
        writer.writerow(["category","origin","listed_url","directory_path","title"])
        for key,name,_ in RULES:
            for r in selected[key]:
                writer.writerow([name,r["origin"],r["listed_url"],r["directory_path"],r["title"]])
    report={"source":"Curlie.org","license":"https://www.curlie.org/docs/en/license.html","total":len(combined),"categories":counts,"live_verified":False}
    (dest/"REPORT.json").write_text(json.dumps(report,ensure_ascii=False,indent=2)+"\n",encoding="utf-8")
    (dest/"SOURCE.txt").write_text("Curlie.org — https://www.curlie.org/ — CC BY 3.0\nhttps://www.curlie.org/docs/en/license.html\nEditorial directory candidates; review rights, current availability and content before approval.\n",encoding="utf-8")
    return report

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("archive",type=pathlib.Path)
    p.add_argument("output",type=pathlib.Path)
    p.add_argument("--per-category",type=int,default=300)
    a=p.parse_args()
    if not 1<=a.per_category<=500 or a.output.exists():
        p.error("1–500 per category; output must be new")
    report=export(prepare(a.archive,a.per_category),a.output,a.per_category)
    print(json.dumps(report,ensure_ascii=False,indent=2))
if __name__=="__main__":
    main()
