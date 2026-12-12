import json,sys
for line in open(sys.argv[1]):
    try:r=json.loads(line)
    except ValueError:
        print(line.strip()[:300]);continue
    if r.get("Action")=="fail":print("FAIL",r.get("Package",""),r.get("Test",""))
    if r.get("Action")=="build-output":print(str(r.get("Output",""))[:300])
