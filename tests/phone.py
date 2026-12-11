#!/usr/bin/env python3
"""A minimal SIP phone for the end-to-end tests.

Registers to Ckiiya Phone with digest auth, answers every INVITE after a
short ring, and replies 200 to OPTIONS (qualify), NOTIFY (message waiting)
and BYE. Each answered call is printed as "ANSWERED <from-user> <call-id>",
so the test can read `docker logs` to see which phone took a call.

  phone.py --server 10.0.0.5:5060 --user 2001 --password secret --ip 172.31.98.11 --port 5062
"""
import argparse
import hashlib
import random
import re
import socket
import sys
import time


def md5(s):
    return hashlib.md5(s.encode()).hexdigest()


def parse(data):
    text = data.decode(errors="replace")
    head, _, body = text.partition("\r\n\r\n")
    lines = head.split("\r\n")
    hdrs = {}
    for ln in lines[1:]:
        k, _, v = ln.partition(":")
        hdrs.setdefault(k.strip().lower(), []).append(v.strip())
    return lines[0], hdrs, body


def h(hdrs, k):
    return hdrs.get(k, [""])[0]


class Phone:
    def __init__(self, a):
        self.a = a
        self.server = (a.server.split(":")[0], int(a.server.split(":")[1]))
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        self.sock.bind((a.ip, a.port))
        self.cseq = 1
        self.callid = "%x@%s" % (random.getrandbits(64), a.ip)
        self.tag = "%x" % random.getrandbits(32)

    def log(self, *x):
        print(*x, flush=True)

    def send(self, msg, addr=None):
        self.sock.sendto(msg.encode(), addr or self.server)

    def register(self, auth=""):
        a = self.a
        uri = "sip:%s:%d" % self.server
        self.send(
            "REGISTER %s SIP/2.0\r\n"
            "Via: SIP/2.0/UDP %s:%d;rport;branch=z9hG4bK%x\r\n"
            "From: <sip:%s@%s>;tag=%s\r\nTo: <sip:%s@%s>\r\nCall-ID: %s\r\nCSeq: %d REGISTER\r\n"
            "Contact: <sip:%s@%s:%d>\r\nExpires: 300\r\nMax-Forwards: 70\r\nUser-Agent: e2e-phone\r\n%s"
            "Content-Length: 0\r\n\r\n"
            % (uri, a.ip, a.port, random.getrandbits(48), a.user, self.server[0], self.tag, a.user, self.server[0],
               self.callid, self.cseq, a.user, a.ip, a.port, auth))
        self.cseq += 1

    def digest(self, challenge, method, uri):
        f = dict(re.findall(r'(\w+)="?([^",]+)"?', challenge))
        ha1 = md5("%s:%s:%s" % (self.a.user, f["realm"], self.a.password))
        ha2 = md5("%s:%s" % (method, uri))
        if "qop" in f:
            cnonce, nc = "%x" % random.getrandbits(32), "00000001"
            resp = md5("%s:%s:%s:%s:auth:%s" % (ha1, f["nonce"], nc, cnonce, ha2))
            return ('Authorization: Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", '
                    'algorithm=MD5, qop=auth, nc=%s, cnonce="%s"%s\r\n'
                    % (self.a.user, f["realm"], f["nonce"], uri, resp, nc, cnonce,
                       ', opaque="%s"' % f["opaque"] if "opaque" in f else ""))
        resp = md5("%s:%s:%s" % (ha1, f["nonce"], ha2))
        return ('Authorization: Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", algorithm=MD5\r\n'
                % (self.a.user, f["realm"], f["nonce"], uri, resp))

    def reply(self, hdrs, addr, code, reason, extra="", body="", totag=None):
        to = h(hdrs, "to")
        if totag and "tag=" not in to:
            to += ";tag=" + totag
        vias = "".join("Via: %s\r\n" % v for v in hdrs.get("via", []))
        self.send("SIP/2.0 %d %s\r\n%sFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\n%sContent-Length: %d\r\n\r\n%s"
                  % (code, reason, vias, h(hdrs, "from"), to, h(hdrs, "call-id"), h(hdrs, "cseq"), extra, len(body), body), addr)

    def run(self):
        a = self.a
        self.register()
        registered_at = 0
        totags = {}
        self.sock.settimeout(1)
        while True:
            if registered_at and time.time() - registered_at > 120:
                registered_at = 0
                self.register()
            try:
                data, addr = self.sock.recvfrom(65535)
            except socket.timeout:
                continue
            first, hdrs, body = parse(data)
            if first.startswith("SIP/2.0"):
                code = int(first.split()[1])
                if "REGISTER" in h(hdrs, "cseq"):
                    if code == 401:
                        self.register(self.digest(h(hdrs, "www-authenticate"), "REGISTER", "sip:%s:%d" % self.server))
                    elif code == 200:
                        if not registered_at:
                            self.log("REGISTERED", a.user)
                        registered_at = time.time()
                    elif code >= 300:
                        self.log("REGISTER FAILED", code)
                continue
            method = first.split()[0]
            cid = h(hdrs, "call-id")
            if method == "INVITE":
                tag = totags.setdefault(cid, "%x" % random.getrandbits(32))
                contact = "Contact: <sip:%s@%s:%d>\r\n" % (a.user, a.ip, a.port)
                self.reply(hdrs, addr, 180, "Ringing", contact, totag=tag)
                time.sleep(a.ring)
                sdp = ("v=0\r\no=- 1 1 IN IP4 %s\r\ns=-\r\nc=IN IP4 %s\r\nt=0 0\r\n"
                       "m=audio %d RTP/AVP 8 0 101\r\na=rtpmap:8 PCMA/8000\r\na=rtpmap:0 PCMU/8000\r\n"
                       "a=rtpmap:101 telephone-event/8000\r\na=sendrecv\r\n" % (a.ip, a.ip, a.port + 1000))
                self.reply(hdrs, addr, 200, "OK", contact + "Content-Type: application/sdp\r\n", sdp, totag=tag)
                frm = re.search(r"sip:([^@>;]+)", h(hdrs, "from"))
                self.log("ANSWERED", frm.group(1) if frm else "?", cid)
            elif method == "ACK":
                pass
            elif method == "CANCEL":
                self.reply(hdrs, addr, 200, "OK")
            else:  # BYE, OPTIONS, NOTIFY, INFO, UPDATE...
                self.reply(hdrs, addr, 200, "OK", totag=totags.get(cid, "%x" % random.getrandbits(32)))
                if method == "BYE":
                    self.log("HANGUP", cid)


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--server", required=True)
    p.add_argument("--user", required=True)
    p.add_argument("--password", required=True)
    p.add_argument("--ip", required=True)
    p.add_argument("--port", type=int, default=5062)
    p.add_argument("--ring", type=float, default=0.3, help="seconds to ring before answering")
    Phone(p.parse_args()).run()


if __name__ == "__main__":
    sys.exit(main())
