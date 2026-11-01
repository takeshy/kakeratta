#!/bin/bash
# Run as root after extracting the reviewed extension bundle into /opt/shared-apps.
set -euo pipefail
umask 077
cd /opt/shared-apps
python3 register.py
bash firewall.sh
while read -r app n; do
  docker network inspect "shared-$app" >/dev/null 2>&1 || \
    docker network create --subnet="172.28.$n.0/24" --opt="com.docker.network.bridge.name=br-$app" "shared-$app"
done < <(python3 -c 'import json; c=json.load(open("additional-apps.json")); [print(k,v["network_index"]) for k,v in c["additional_apps"].items()]')
systemctl restart shared-control
while read -r app; do
  python3 deploy.py --app "$app"
done < <(python3 -c 'import json; print("\n".join(json.load(open("additional-apps.json"))["additional_apps"]))')
cp nginx.conf /etc/nginx/nginx.conf
nginx -t
systemctl reload nginx
python3 register.py --persist
