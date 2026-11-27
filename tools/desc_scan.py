import re, codecs, sys
path = sys.argv[1]
text = open(path, 'r', errors='ignore').read()
# find the serialized descriptor bytes literal(s)
lits = re.findall(r"b'((?:[^'\\]|\\.)*)'", text)
blob = b''
for lit in lits:
    try:
        b = codecs.escape_decode(lit.encode())[0]
    except Exception:
        continue
    if len(b) > len(blob):
        blob = b
# extract printable ascii runs
runs = re.findall(rb'[ -~]{4,}', blob)
names = [r.decode() for r in runs]
# method names: CamelCase verbs used by this API
verbs = ('List','Get','Send','Create','Update','Delete','Watch','Stream','Presign','Start','Stop','Archive','Search','Add','Remove','Set','Fork','Cancel','Approve','Reject','Run','Trigger','Sync','Check','Fetch','Generate','Upload','Download','Connect','Disconnect','Enable','Disable','Publish','Install','Uninstall')
methods = sorted(set(n for n in names if n.startswith(verbs) and 'Request' not in n and 'Response' not in n and len(n) < 60))
for m in methods:
    print(m)
print('TOTAL_METHOD_CANDIDATES:', len(methods))
