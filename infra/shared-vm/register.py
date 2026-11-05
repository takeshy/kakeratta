"""Merge non-secret app registrations; retain deployed images and recovery state."""
import argparse
import base64
import fcntl
import json
import os
import re
import urllib.request
from pathlib import Path

ROOT = Path('/opt/shared-apps')
RESERVED = {'gemihub', 'kakeratta', 'geo'}



def nginx_server(app):
    """Host routing for one additional app. Proxy headers, including WebSocket
    upgrades, are inherited from nginx.conf: a location-level proxy_set_header
    would drop all of them."""
    return ('server {\n    listen 8080;\n    server_name ' + ' '.join(app['hosts']) + ';\n'
            '    client_max_body_size 110m;\n'
            '    location / {\n'
            '        proxy_pass http://127.0.0.1:' + str(app['port']) + ';\n'
            '        proxy_buffering off;\n'
            '    }\n}\n')

def merge(config, registration):
    config = json.loads(json.dumps(config))
    apps = registration['additional_apps']
    networks = {1: 'gemihub', 2: 'kakeratta', 3: 'geo'}
    ports = {app['port']: app['identity'] for app in config['apps'].values()}
    for name, identity in config['identities'].items():
        if 'network_index' in identity:
            networks[identity['network_index']] = name
    for name, app in apps.items():
        if not re.fullmatch(r'[a-z][a-z0-9-]{0,11}', name) or name in RESERVED:
            raise ValueError('Invalid additional runtime name')
        index, port = app['network_index'], app['port']
        if not isinstance(index, int) or not 4 <= index <= 254 or networks.get(index, name) != name:
            raise ValueError('Runtime network conflicts with another identity')
        if not isinstance(port, int) or not 8105 <= port <= 65535 or ports.get(port, name) != name:
            raise ValueError('Runtime port conflicts with another identity')
        if not app['hosts'] or any(not re.fullmatch(r'(\*\.)?[a-z0-9][a-z0-9.-]*\.[a-z]{2,}', host) for host in app['hosts']):
            raise ValueError('Invalid runtime host')
        if set(app['env']) & set(app['secrets']):
            raise ValueError('Secret references must not overlap literal environment settings')
        if any(key in app['env'] for key in ['SESSION_SECRET', 'GOOGLE_CLIENT_SECRET', 'GOOGLE_APPLICATION_CREDENTIALS']):
            raise ValueError('Secret payloads and credential files must not be registered')
        existing = config['apps'].get(name)
        config['identities'][name] = {'account': app['account'], 'project': app['project'], 'network_index': index}
        config['apps'][name] = {key: app[key] for key in ['account', 'network_index', 'port', 'memory', 'image', 'env', 'secrets']}
        config['apps'][name]['identity'] = name
        # A reboot or settings update must never restore the initial bootstrap image.
        if existing:
            config['apps'][name]['image'] = existing['image']
        networks[index], ports[port] = name, name
    return config


def persist(config):
    from control import metadata
    secret = metadata('instance/attributes/shared-runtime-secret').decode().rsplit('/versions/', 1)[0]
    token = json.loads(metadata('instance/service-accounts/default/token'))['access_token']
    body = {'payload': {'data': base64.b64encode(json.dumps(config).encode()).decode()}}
    request = urllib.request.Request('https://secretmanager.googleapis.com/v1/' + secret + ':addVersion',
                                    data=json.dumps(body).encode(),
                                    headers={'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'})
    with urllib.request.urlopen(request, timeout=30):
        pass  # Never print the manifest or payload.


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--persist', action='store_true', help='Back up the current running manifest to Secret Manager')
    args = parser.parse_args()
    os.umask(0o077)
    with open(ROOT / 'deploy.lock', 'w') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        config = json.loads((ROOT / 'runtime.json').read_text())
        if args.persist:
            persist(config)
            return
        registration = json.loads((ROOT / 'additional-apps.json').read_text())
        updated = merge(config, registration)
        target = ROOT / 'nginx-apps'
        target.mkdir(exist_ok=True, mode=0o755)
        for name, app in registration['additional_apps'].items():
            (target / (name + '.conf')).write_text(nginx_server(app))
            (target / (name + '.conf')).chmod(0o644)
        pending = ROOT / 'runtime.next'
        pending.write_text(json.dumps(updated, indent=2))
        pending.replace(ROOT / 'runtime.json')


if __name__ == '__main__':
    main()
