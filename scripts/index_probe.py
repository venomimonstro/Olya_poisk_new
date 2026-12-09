"""Shared, non-mutating Manticore search probe."""
import json

def body():
    # Manticore's native search API accepts a match_all query and a
    # list of source field names, not an Elasticsearch boolean selector.
    return json.dumps({'table':'oly_web','query':{'match_all':{}},
                       'limit':1,'_source':['document_id']})

def check(code,raw):
    if code!=200:
        # Only expose an HTTP status here: response bodies can contain data.
        raise ValueError('index search probe HTTP '+str(code))
    try:obj=json.loads(raw)
    except (ValueError,TypeError) as e:raise ValueError('invalid index search JSON') from e
    if not isinstance(obj,dict) or obj.get('error') or obj.get('warning') or obj.get('timed_out') or not isinstance(obj.get('hits'),dict):
        raise ValueError('invalid index search result')
    hits=obj['hits']
    if not isinstance(hits.get('hits'),list) or not isinstance(hits.get('total'),int):
        raise ValueError('invalid index search hit structure')
    return hits['total']
