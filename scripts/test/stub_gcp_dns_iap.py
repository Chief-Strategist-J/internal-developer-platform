#!/usr/bin/env python3
"""Local stand-in for the Cloud DNS and IAP calls made by DNS-first preview teardown.

Usage: python3 scripts/test/stub_gcp_dns_iap.py <port>
Paths mirror config/endpoints.yaml (gcp_cloud_dns_rrset_delete_path, gcp_iap_policy_get_path, gcp_iap_policy_set_path).
Each request is printed to stderr so a teardown can be followed end to end. Not for production use.
"""
import json
import re
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

DNS_DELETE = re.compile(r"^/dns/v1/projects/([^/]+)/managedZones/([^/]+)/rrsets/([^/]+)/A$")
IAP_POLICY = re.compile(r"^/v1/projects/([^/]+)/iap_web/compute/services/([^/:]+):(getIamPolicy|setIamPolicy)$")
EMPTY_POLICY = {"bindings": [], "etag": "stub", "version": 3}


class Handler(BaseHTTPRequestHandler):
    def _reply(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _log(self, note):
        print(f"{self.command} {self.path} -> {note}", file=sys.stderr, flush=True)

    def do_DELETE(self):
        if DNS_DELETE.match(self.path):
            self._log("200 record deleted")
            return self._reply(200, {})
        self._log("404 unknown path")
        self._reply(404, {"error": "unknown path"})

    def do_POST(self):
        length = int(self.headers.get("Content-Length") or 0)
        payload = json.loads(self.rfile.read(length) or b"{}")
        match = IAP_POLICY.match(self.path)
        if not match:
            self._log("404 unknown path")
            return self._reply(404, {"error": "unknown path"})
        if match.group(3) == "getIamPolicy":
            self._log("200 empty policy")
            return self._reply(200, EMPTY_POLICY)
        self._log("200 policy stored")
        self._reply(200, payload.get("policy", EMPTY_POLICY))

    def log_message(self, *_):
        pass


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: stub_gcp_dns_iap.py <port>")
    HTTPServer(("127.0.0.1", int(sys.argv[1])), Handler).serve_forever()
