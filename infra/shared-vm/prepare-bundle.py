"""Build an extension archive from a Terraform registration output, without secrets."""
import argparse
import hashlib
import re
import io
import json
import tarfile
from pathlib import Path
from register import merge

FILES = ['control.py', 'deploy.py', 'register.py', 'firewall.sh', 'nginx.conf',
         'install-additional.sh', 'shared-control.service', 'shared-firewall.service']


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--registration', required=True)
    parser.add_argument('--output', required=True)
    parser.add_argument('--tfvars', help='Merge the registration into the existing private terraform.tfvars')
    args = parser.parse_args()
    registration = json.loads(Path(args.registration).read_text())
    merge({'apps': {}, 'identities': {}}, registration)
    content = json.dumps(registration, indent=2).encode()
    with tarfile.open(args.output, 'w:gz') as archive:
        for name in FILES:
            archive.add(Path(__file__).parent / name, arcname=name)
        entry = tarfile.TarInfo('additional-apps.json')
        entry.size, entry.mode = len(content), 0o600
        archive.addfile(entry, io.BytesIO(content))
    object_name = 'extensions/' + hashlib.sha256(Path(args.output).read_bytes()).hexdigest() + '.tar.gz'
    if args.tfvars:
        path = Path(args.tfvars)
        existing = path.read_text()
        begin, end = '# BEGIN additional apps', '# END additional apps'
        existing = re.sub(re.escape(begin) + r'.*?' + re.escape(end) + r'\n?', '', existing, flags=re.S)
        values = {**registration, 'additional_bundle_object': object_name}
        for key in values:
            if re.search(r'^\s*' + re.escape(key) + r'\s*=', existing, re.M):
                raise ValueError('Merge the existing additional app variables before generating the managed block')
        lines = [begin]
        for key, value in values.items():
            encoded = json.dumps(value, indent=2).replace('${', '$${').replace('%{', '%%{')
            lines.append(key + ' = ' + encoded)
        lines.append(end)
        path.write_text(existing.rstrip() + '\n\n' + '\n'.join(lines) + '\n')
        path.chmod(0o600)
    print(object_name)


if __name__ == '__main__':
    main()
