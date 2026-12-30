import base64,json,os,pathlib,struct,subprocess,sys,threading
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
import tempfile, atexit
fixture_dir=tempfile.TemporaryDirectory(prefix='bloodcat-native-fixture-')
atexit.register(fixture_dir.cleanup)
root=pathlib.Path(fixture_dir.name)
stun_path=sys.argv[1]
def key(i):
 def w(x):return struct.pack('>I',len(x))+x
 return 'ssh-ed25519 '+base64.b64encode(w(b'ssh-ed25519')+w(bytes([i])*32)).decode()+' fixture'
a,b=key(1),key(2)
(root/'authorized_keys').write_text('# from a file\n'+b+'\n',encoding='utf-8')
(root/'malformed').write_text('not a public key\n',encoding='utf-8')
(root/'empty').write_text('# no keys\n',encoding='utf-8')
(root/'huge').write_bytes(b' '*((1<<20)+1))
class Handler(BaseHTTPRequestHandler):
 def log_message(self,*args): pass
 def do_GET(self):
  if self.path.startswith('/derp-'):
   if self.headers.get('Tailcat-Mode')!=('server' if self.path=='/derp-server' else 'client'):
    self.send_response(400);self.end_headers();return
   if self.path=='/derp-revalidate' and self.headers.get('If-None-Match')=='old':
    self.send_response(304);self.end_headers();return
   if self.path=='/derp-bad':
    body=b'bad JSON'
   elif self.path in ('/derp-ok','/derp-revalidate','/derp-server'):
    body=b'{"Regions":{"1":{"RegionID":1}}}'
   else:
    self.send_response(503);self.end_headers();return
   self.send_response(200);self.send_header('ETag','new');self.send_header('Content-Length',str(len(body)));self.end_headers();self.wfile.write(body);return
  if self.headers.get('User-Agent')!='tailcat':
   self.send_response(400);self.end_headers();return
  bodies={'/alice.keys':(a+'\n').encode(),'/malformed.keys':b'not a key\n','/empty.keys':b'# no keys\n','/oversize.keys':b' '*((1<<20)+1)}
  if self.path not in bodies:self.send_response(404);self.end_headers();return
  body=bodies[self.path];self.send_response(200);self.send_header('Content-Length',str(len(body)));self.end_headers();self.wfile.write(body)
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);th=threading.Thread(target=server.serve_forever,daemon=True);th.start()
stun=subprocess.Popen([stun_path],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
cfg={'stun_map':json.loads(stun.stdout.readline()),'base':f'http://127.0.0.1:{server.server_port}/','root':str(root),'literal':a,'other':b}
(root/'config.json').write_text(json.dumps(cfg),encoding='utf-8')
env=os.environ.copy();env['BLOODCAT_NATIVE_SSH_FIXTURE']=str(root/'config.json')
try:raise SystemExit(subprocess.call(sys.argv[2:],env=env))
finally:
 stun.stdin.close();stun.wait(timeout=5)
 server.shutdown();server.server_close();th.join()



