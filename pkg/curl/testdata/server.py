import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
class H(BaseHTTPRequestHandler):
    def do_POST(self):
        body=self.rfile.read(int(self.headers['Content-Length']))
        self.send_response(404 if self.path=='/missing' else 200); self.end_headers()
        if self.path=='/echo': self.wfile.write((self.headers['Authorization']+'\n').encode()+body)
        if self.path=='/slow':
            self.wfile.write(b'one'); self.wfile.flush(); time.sleep(0.8); self.wfile.write(b'two')
    def log_message(self,*a): pass
ThreadingHTTPServer(('127.0.0.1',18080),H).serve_forever()
