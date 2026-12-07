#!/usr/bin/python
# -*- coding: utf-8 -*-

# Copyright: (c) 2025, Endre Szabo
# GNU General Public License v3.0+ (see COPYING or https://www.gnu.org/licenses/gpl-3.0.txt)

from __future__ import absolute_import, division, print_function
__metaclass__ = type

DOCUMENTATION = r'''
---
module: dynamicrecords_rrset
short_description: Manage DNS records in CoreDNS DynamicRecords plugin
version_added: "1.0.0"
description:
    - Manages DNS resource record sets (RRsets) in the CoreDNS DynamicRecords plugin
    - Supports adding, updating, and deleting DNS records via the plugin's HTTPS API
    - Requires mTLS authentication with client certificates
    - Records have configurable TTL and expiry times
author:
    - Endre Szabo
options:
    state:
        description:
            - Whether the RRset should exist or not
        type: str
        choices: [ present, absent ]
        default: present
    api_url:
        description:
            - URL of a single DynamicRecords API endpoint
            - Should include protocol and port (e.g., https://localhost:8053)
            - Either C(api_url) or C(api_urls) (or both) must be provided
        type: str
        required: false
    api_urls:
        description:
            - List of DynamicRecords API endpoints to update concurrently
            - The operation is fanned out to all endpoints in parallel from a
              single module invocation (e.g. every authoritative nameserver for an
              ACME DNS-01 challenge), so total time is that of the slowest server
              rather than the sum of all of them
            - Merged with C(api_url) if both are given
        type: list
        elements: str
        required: false
    records:
        description:
            - List of DNS records in RFC1035 zone file format
            - Required for both present and absent states
            - Each record should be a complete zone file entry
            - QName and QType are automatically extracted from the records
        type: list
        elements: str
        required: true
    ttl:
        description:
            - Optional TTL override in seconds
            - If not specified, uses TTL from the RFC1035 records or plugin's default_ttl
        type: int
        required: false
    expiry:
        description:
            - Unix timestamp when records should expire
            - Optional. If omitted, the module computes it as current epoch + TTL,
              where TTL is the C(ttl) parameter if set, otherwise the TTL of the
              first record, otherwise 300 (the plugin's default_ttl).
        type: int
        required: false
    replace:
        description:
            - When C(true), discard all existing batches for the same qname+qtype and replace
              them with this single new batch.
            - When C(false) (the default), the new records are added as an independent batch
              alongside any existing batches for the same qname+qtype. This is the correct
              mode for ACME DNS-01 wildcard challenges where two concurrent renewal jobs each
              need their own TXT token visible simultaneously.
            - Only meaningful when C(state=present).
        type: bool
        default: false
        required: false
    client_cert:
        description:
            - Path to client certificate file for mTLS authentication
        type: path
        required: true
    client_key:
        description:
            - Path to client private key file for mTLS authentication
        type: path
        required: true
    ca_cert:
        description:
            - Path to CA certificate file for server verification
        type: path
        required: true
    validate_certs:
        description:
            - Whether to validate SSL certificates
        type: bool
        default: true
    timeout:
        description:
            - Timeout for API requests in seconds
        type: int
        default: 30
    health_check:
        description:
            - When C(true) (the default), the module probes the API's /health
              endpoint before performing the operation, giving a clearer error if
              the endpoint is unreachable.
            - Set to C(false) to skip the probe and save one round trip per call.
              Useful when talking to distant servers where latency dominates; the
              health check and the operation already share one TLS connection.
        type: bool
        default: true
        required: false
    strict:
        description:
            - Controls the failure policy when fanning out to multiple endpoints.
            - When C(true) (the default), the task fails if I(any) endpoint fails.
              This is the safe choice for ACME DNS-01, where the CA may query any
              authoritative nameserver and the record must be present on all of them.
            - When C(false), the task fails only if I(all) endpoints fail; a partial
              success is reported as changed. The per-server breakdown is always
              available in the C(endpoint_results) return value.
        type: bool
        default: true
        required: false
notes:
    - Requires the requests library
    - All certificate paths must be accessible from the Ansible control node or target host
requirements:
    - requests >= 2.20.0
'''

EXAMPLES = r'''
# Add A records for a host
- name: Add A records for web server
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    records:
      - "web.example.com. 300 IN A 192.0.2.10"
      - "web.example.com. 300 IN A 192.0.2.11"
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# Add an A record without expiry or ttl (expiry auto-computed as now + record TTL)
- name: Add A record with auto-computed expiry
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    records:
      - "auto.example.com. 300 IN A 192.0.2.20"
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt
  # expiry omitted -> now + 300s (the record's TTL)

# Add AAAA record with specific expiry
- name: Add temporary IPv6 record
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    ttl: 60
    expiry: "{{ ansible_date_time.epoch | int + 3600 }}"
    records:
      - "temp.example.com. 60 IN AAAA 2001:db8::1"
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# Add CNAME record
- name: Add CNAME for service
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    records:
      - "service.example.com. 300 IN CNAME web.example.com."
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# Add TXT record
- name: Add TXT record
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    records:
      - '_acme-challenge.example.com. 120 IN TXT "validation-token-here"'
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# ACME DNS-01 wildcard challenge: add a token without disturbing tokens from other renewal jobs
- name: Add ACME challenge token (append, do not replace existing tokens)
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    ttl: 120
    records:
      - '_acme-challenge.example.com. 120 IN TXT "{{ acme_token }}"'
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt
  # replace defaults to false — the token is appended as its own batch

# ACME DNS-01: publish the token to every authoritative nameserver at once
# (one task, concurrent fan-out — total time is that of the slowest server)
- name: Publish ACME challenge on all nameservers
  dynamicrecords_rrset:
    api_urls: "{{ groups['dynrecords'] | map('regex_replace', '^(.*)$', 'https://vsh01.\\1.df.gl:8053') | list }}"
    health_check: false
    records:
      - '_acme-challenge.example.com. 120 IN TXT "{{ acme_token }}"'
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt
  # strict defaults to true — the task fails if any nameserver could not be updated

# Clean up exactly one ACME token after validation (leaves other tokens intact)
- name: Remove ACME challenge token
  dynamicrecords_rrset:
    state: absent
    api_url: https://dns-server:8053
    records:
      - '_acme-challenge.example.com. 120 IN TXT "{{ acme_token }}"'
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# Add SRV record for service discovery
- name: Add SRV record
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    records:
      - "_http._tcp.example.com. 300 IN SRV 10 60 8080 server1.example.com."
      - "_http._tcp.example.com. 300 IN SRV 10 40 8080 server2.example.com."
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# Delete specific records (matches by exact RR values)
- name: Remove specific DNS records
  dynamicrecords_rrset:
    state: absent
    api_url: https://dns-server:8053
    records:
      - "old.example.com. 300 IN A 192.0.2.99"
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt

# Add record without certificate validation (not recommended for production)
- name: Add record with validation disabled
  dynamicrecords_rrset:
    api_url: https://dns-server:8053
    records:
      - "test.example.com. 60 IN A 203.0.113.1"
    client_cert: /etc/ssl/client.crt
    client_key: /etc/ssl/client.key
    ca_cert: /etc/ssl/ca.crt
    validate_certs: false
'''

RETURN = r'''
message:
    description: Status message from the API
    type: str
    returned: always
    sample: "Added 2 records for web.example.com./A"
qname:
    description: The fully qualified domain name that was managed
    type: str
    returned: always
    sample: "web.example.com."
qtype:
    description: The record type that was managed
    type: str
    returned: always
    sample: "A"
record_count:
    description: Number of records added (only for state=present)
    type: int
    returned: when state=present
    sample: 2
api_response:
    description: Full API response from the server (only when a single endpoint is targeted)
    type: dict
    returned: on success with a single endpoint
    sample: {"status": "success", "message": "Added 2 records for web.example.com./A"}
endpoint_results:
    description: Per-endpoint outcome, keyed by API URL. Always present, including
        for a single endpoint. (Not named C(results), which Ansible reserves.)
    type: dict
    returned: always
    sample:
        "https://ns1.example.com:8053":
            ok: true
            changed: true
            message: "Added 1 records for _acme-challenge.example.com./TXT"
            error: null
        "https://ns2.example.com:8053":
            ok: false
            changed: false
            message: ""
            error: "Connection error: ..."
'''

import json
import time
import traceback
from concurrent.futures import ThreadPoolExecutor

try:
    import requests
    HAS_REQUESTS = True
except ImportError:
    HAS_REQUESTS = False
    REQUESTS_IMPORT_ERROR = traceback.format_exc()

from ansible.module_utils.basic import AnsibleModule, missing_required_lib

# Fallback TTL used for the computed expiry when neither the ttl parameter nor a
# per-record TTL is available. Matches the plugin's default_ttl (setup.go).
DEFAULT_TTL = 300


def effective_ttl(ttl, records):
    """Determine the TTL used to compute a fallback expiry (now + ttl).

    Precedence: explicit ttl parameter, then the TTL parsed from the first
    record (RFC1035 field index 1, e.g. "name. 300 IN A 192.0.2.10"), then
    DEFAULT_TTL.
    """
    if ttl is not None:
        return ttl

    try:
        fields = records[0].split()
        # name TTL IN TYPE rdata... -> TTL is field index 1
        return int(fields[1])
    except (IndexError, ValueError, TypeError):
        return DEFAULT_TTL


def build_session(client_cert, client_key, ca_cert, validate_certs):
    """Create a requests.Session with mTLS configured once.

    Reusing a single session across the health check and the actual operation
    lets them share one TLS connection (HTTP keep-alive), avoiding a second
    handshake per module call.
    """
    session = requests.Session()
    session.cert = (client_cert, client_key)
    session.verify = ca_cert if validate_certs else False
    return session


def format_request_error(e):
    """Return a human-readable message for a requests/HTTP exception.

    Unlike a fail_json helper, this only builds a string so it is safe to call
    from worker threads; the main thread decides how to surface it.
    """
    if isinstance(e, requests.exceptions.SSLError):
        return f"SSL/TLS error: {str(e)}"
    if isinstance(e, requests.exceptions.ConnectionError):
        return f"Connection error: {str(e)}"
    if isinstance(e, requests.exceptions.Timeout):
        return f"Request timeout: {str(e)}"
    if isinstance(e, requests.exceptions.HTTPError):
        return f"HTTP error: {e.response.status_code} - {e.response.text}"
    return f"Unexpected error: {str(e)}"


def process_server(api_url, state, records, ttl, expiry, replace, timeout,
                   health_check, client_cert, client_key, ca_cert, validate_certs):
    """Run the operation against a single endpoint.

    Never raises: any failure is captured in the returned dict so it can be run
    concurrently for many servers and aggregated by the caller. Each call uses
    its own session (sessions are not safe to share across threads); the health
    check and the operation share that one session's keep-alive connection.
    """
    api_url = api_url.rstrip('/')
    outcome = {
        'server': api_url,
        'ok': False,
        'changed': False,
        'message': '',
        'error': None,
    }

    session = build_session(client_cert, client_key, ca_cert, validate_certs)
    try:
        if health_check:
            resp = session.get(f"{api_url}/health", timeout=timeout)
            resp.raise_for_status()

        if state == 'present':
            payload = {"records": records, "replace": replace}
            if ttl is not None:
                payload["ttl"] = ttl
            if expiry is not None:
                payload["expiry"] = expiry
            resp = session.post(f"{api_url}/records", json=payload, timeout=timeout)
        else:
            resp = session.delete(f"{api_url}/records/delete",
                                  json={"records": records}, timeout=timeout)

        resp.raise_for_status()
        api_response = resp.json()
        outcome['ok'] = True
        outcome['changed'] = True
        outcome['message'] = api_response.get(
            'message',
            'Records added successfully' if state == 'present' else 'Records deleted successfully')
        outcome['api_response'] = api_response
    except Exception as e:
        outcome['error'] = format_request_error(e)
        if not isinstance(e, requests.exceptions.RequestException):
            outcome['exception'] = traceback.format_exc()
    finally:
        session.close()

    return outcome


def run_module():
    module_args = dict(
        state=dict(type='str', default='present', choices=['present', 'absent']),
        api_url=dict(type='str', required=False),
        api_urls=dict(type='list', elements='str', required=False),
        records=dict(type='list', elements='str', required=True),
        ttl=dict(type='int', required=False),
        expiry=dict(type='int', required=False),
        replace=dict(type='bool', default=False),
        client_cert=dict(type='path', required=True),
        client_key=dict(type='path', required=True),
        ca_cert=dict(type='path', required=True),
        validate_certs=dict(type='bool', default=True),
        timeout=dict(type='int', default=30),
        health_check=dict(type='bool', default=True),
        strict=dict(type='bool', default=True),
    )

    result = dict(
        changed=False,
        message='',
        qname='',
        qtype='',
    )

    module = AnsibleModule(
        argument_spec=module_args,
        supports_check_mode=True,
        required_one_of=[['api_url', 'api_urls']],
    )

    if not HAS_REQUESTS:
        module.fail_json(msg=missing_required_lib('requests'),
                        exception=REQUESTS_IMPORT_ERROR)

    state = module.params['state']
    records = module.params['records']
    ttl = module.params['ttl']
    expiry = module.params['expiry']
    replace = module.params['replace']
    client_cert = module.params['client_cert']
    client_key = module.params['client_key']
    ca_cert = module.params['ca_cert']
    validate_certs = module.params['validate_certs']
    timeout = module.params['timeout']
    health_check = module.params['health_check']
    strict = module.params['strict']

    # Merge api_url and api_urls into a single de-duplicated, order-preserving list.
    endpoints = []
    for url in ([module.params['api_url']] if module.params['api_url'] else []) + \
            (module.params['api_urls'] or []):
        url = url.rstrip('/')
        if url and url not in endpoints:
            endpoints.append(url)

    if not endpoints:
        module.fail_json(msg="No API endpoints provided (set api_url and/or api_urls)")

    # The server requires an expiry timestamp. When the user omits it, compute
    # it from the current time plus the effective TTL (ttl param, else the
    # first record's TTL, else DEFAULT_TTL).
    if expiry is None:
        expiry = int(time.time()) + effective_ttl(ttl, records)

    # Parse first record to extract qname and qtype for output
    # The API will validate and extract these values
    try:
        # Simple parsing to extract qname and qtype for display
        first_record = records[0].split()
        if len(first_record) >= 4:
            qname = first_record[0]
            qtype = first_record[3]
        else:
            qname = "unknown"
            qtype = "unknown"
    except Exception:
        qname = "unknown"
        qtype = "unknown"

    result['qname'] = qname
    result['qtype'] = qtype

    if module.check_mode:
        result['changed'] = True
        result['message'] = (f"Would {'add' if state == 'present' else 'delete'} "
                             f"records for {qname}/{qtype} on {len(endpoints)} endpoint(s)")
        module.exit_json(**result)

    # Fan out to every endpoint concurrently so total time is the slowest server
    # rather than the sum of all of them (mirrors the Go client's fanout package).
    outcomes = []
    with ThreadPoolExecutor(max_workers=len(endpoints)) as executor:
        futures = [
            executor.submit(process_server, url, state, records, ttl, expiry,
                            replace, timeout, health_check,
                            client_cert, client_key, ca_cert, validate_certs)
            for url in endpoints
        ]
        for future in futures:
            outcomes.append(future.result())

    outcomes.sort(key=lambda o: o['server'])
    results_map = {o['server']: {k: v for k, v in o.items() if k != 'server'}
                   for o in outcomes}
    # NOTE: 'results' is a reserved key in Ansible module returns (used by the
    # loop machinery), so expose the per-endpoint map under 'endpoint_results'.
    result['endpoint_results'] = results_map

    succeeded = [o for o in outcomes if o['ok']]
    failed = [o for o in outcomes if not o['ok']]

    result['changed'] = len(succeeded) > 0
    if state == 'present':
        result['record_count'] = len(records)
    if len(endpoints) == 1 and outcomes[0].get('api_response') is not None:
        # Preserve the single-endpoint return shape for backward compatibility.
        result['api_response'] = outcomes[0]['api_response']

    result['message'] = f"{len(succeeded)}/{len(outcomes)} endpoint(s) succeeded"

    # Failure policy: strict fails on any failure; otherwise only when all fail.
    should_fail = bool(failed) if strict else (len(succeeded) == 0)
    if should_fail:
        detail = "; ".join(f"{o['server']}: {o['error']}" for o in failed)
        module.fail_json(msg=f"{len(failed)}/{len(outcomes)} endpoint(s) failed: {detail}",
                         **result)

    module.exit_json(**result)


def main():
    run_module()


if __name__ == '__main__':
    main()
